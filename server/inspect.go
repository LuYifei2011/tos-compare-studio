package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"path"
	"unicode"
	"unicode/utf8"

	tosapp "github.com/LuYifei2011/tos-app-kit/go"
	"github.com/LuYifei2011/tos-app-kit/go/files"
)

const previewLimit = 1 << 20

type inspection struct {
	Size       int64         `json:"size"`
	ModifiedAt string        `json:"modifiedAt,omitempty"`
	SHA256     string        `json:"sha256"`
	Text       *string       `json:"text,omitempty"`
	Image      *imagePreview `json:"image,omitempty"`
}

type inputFile interface {
	io.ReadCloser
	Entry() files.Entry
	Verify() error
}

func (a *application) open(r *http.Request, name string) (inputFile, error) {
	if a.dev {
		return a.demo.open(name)
	}
	return a.files.Open(r, name)
}

func (a *application) inspect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Left    string `json:"left"`
		Right   string `json:"right"`
		Preview bool   `json:"preview"`
	}
	if tosapp.DecodeJSON(w, r, &body, 32<<10) != nil || !path.IsAbs(body.Left) || !path.IsAbs(body.Right) {
		writeFailure(w, &apiError{400, "FILE_INVALID_PATH"})
		return
	}

	select {
	case a.inspections <- struct{}{}:
		defer func() { <-a.inspections }()
	default:
		writeFailure(w, &apiError{429, "INSPECT_BUSY"})
		return
	}

	// At most one pair can retain preview bytes, decode a GIF and expand
	// both previews into a base64 JSON response. Hash-only scans still run.
	if body.Preview {
		if !a.preview.TryLock() {
			writeFailure(w, &apiError{429, "INSPECT_BUSY"})
			return
		}
		defer a.preview.Unlock()
	}

	left, err := a.open(r, body.Left)
	if err != nil {
		writeFailure(w, err)
		return
	}
	defer left.Close()
	right, err := a.open(r, body.Right)
	if err != nil {
		writeFailure(w, err)
		return
	}
	defer right.Close()

	leftResult, err := inspectFile(left, body.Preview)
	if err != nil {
		writeFailure(w, err)
		return
	}
	rightResult, err := inspectFile(right, body.Preview)
	if err != nil {
		writeFailure(w, err)
		return
	}
	// Verify both after the second download. A long read of the right side
	// can otherwise mask a concurrent change on the left.
	for _, f := range []inputFile{left, right} {
		if err := f.Verify(); err != nil {
			writeFailure(w, err)
			return
		}
	}
	if leftResult.Image == nil || rightResult.Image == nil {
		leftResult.Image, rightResult.Image = nil, nil
	}
	tosapp.WriteJSON(w, 200, map[string]inspection{"left": leftResult, "right": rightResult})
}

func inspectFile(f inputFile, preview bool) (inspection, error) {
	entry := f.Entry()
	hash := sha256.New()
	var data bytes.Buffer
	var dst io.Writer = hash
	include := preview && *entry.Size <= imageByteLimit
	if include {
		data.Grow(int(*entry.Size))
		dst = io.MultiWriter(hash, &data)
	}
	n, err := io.Copy(dst, f)
	if err != nil {
		return inspection{}, err
	}
	if n != *entry.Size {
		return inspection{}, files.ErrFileChanged
	}

	result := inspection{Size: n, ModifiedAt: entry.ModifiedAt, SHA256: hex.EncodeToString(hash.Sum(nil))}
	if !include {
		return result, nil
	}
	if picture, recognized := previewImage(data.Bytes()); recognized {
		result.Image = picture
	} else if n <= previewLimit && utf8.Valid(data.Bytes()) && bytes.IndexFunc(data.Bytes(), binaryControl) == -1 {
		text := data.String()
		result.Text = &text
	}
	return result, nil
}

func binaryControl(r rune) bool {
	return r != '\r' && r != '\n' && r != '\t' && r != '\f' && unicode.IsControl(r)
}
