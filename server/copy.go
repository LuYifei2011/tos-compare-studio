package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"
	"unicode"

	tosapp "github.com/LuYifei2011/tos-app-kit/go"
	"github.com/LuYifei2011/tos-app-kit/go/files"
)

type copySnapshot struct {
	Size       *int64     `json:"size"`
	ModifiedAt string     `json:"modifiedAt"`
	SHA256     copyDigest `json:"sha256,omitempty"`
}

// An explicitly supplied empty or null digest must not silently reduce an
// overwrite to a metadata-only check. Only omission opts out of hashing.
type copyDigest string

func (d *copyDigest) UnmarshalJSON(data []byte) error {
	var value string
	if json.Unmarshal(data, &value) != nil || len(value) != 64 || strings.Trim(value, "0123456789abcdef") != "" {
		return copyInvalid
	}
	*d = copyDigest(value)
	return nil
}

type copyRequest struct {
	FromRoot  string        `json:"fromRoot"`
	ToRoot    string        `json:"toRoot"`
	Relative  string        `json:"relative"`
	Source    *copySnapshot `json:"source"`
	Target    *copySnapshot `json:"target"`
	Overwrite bool          `json:"overwrite"`
}

type copyBackend interface {
	Stat(*http.Request, string) (*files.Entry, error)
	Mkdir(*http.Request, string) error
	Copy(r *http.Request, source, directory string, overwrite bool) (queued bool, err error)
}

var (
	copyInvalid     = &apiError{400, "COPY_INVALID"}
	copyChanged     = &apiError{409, "COPY_CHANGED"}
	copyUnconfirmed = &apiError{502, "COPY_UNCONFIRMED"}
	copyInProgress  sync.Map // Only active requests. Never hold credentials or file data.
)

func (a *application) copyFile(w http.ResponseWriter, r *http.Request) {
	var plan copyRequest
	if tosapp.DecodeJSON(w, r, &plan, 32<<10) != nil {
		writeFailure(w, copyInvalid)
		return
	}
	queued, err := plan.execute(r, a)
	if err != nil {
		writeFailure(w, err)
		return
	}
	tosapp.WriteJSON(w, http.StatusOK, map[string]bool{"queued": queued})
}

func (s *copySnapshot) valid() bool {
	return s != nil && s.Size != nil && *s.Size >= 0
}

func (s *copySnapshot) matches(entry *files.Entry) bool {
	return s != nil && entry != nil && entry.Kind == "file" && entry.Size != nil &&
		*s.Size == *entry.Size && s.ModifiedAt == entry.ModifiedAt
}

// TOS may expose a personal directory under either spelling.
func copyIdentity(name string) string {
	volume, rest, _ := strings.Cut(strings.TrimPrefix(name, "/"), "/")
	if strings.HasPrefix(volume, "Volume") && strings.HasPrefix(rest, "homes/") {
		return "/home/" + strings.TrimPrefix(rest, "homes/")
	}
	return name
}

func (p copyRequest) valid() bool {
	if !p.Source.valid() || (p.Target != nil) != p.Overwrite || (p.Overwrite && !p.Target.valid()) {
		return false
	}
	if (p.Source.SHA256 != "") != (p.Overwrite && p.Target.SHA256 != "") {
		return false
	}
	if p.Relative == "." || !fs.ValidPath(p.Relative) || strings.Contains(p.Relative, "\\") || strings.ContainsFunc(p.Relative, unicode.IsControl) {
		return false
	}
	for _, root := range []string{p.FromRoot, p.ToRoot} {
		if !path.IsAbs(root) || path.Clean(root) != root || strings.Count(root, "/") < 2 || len(root)+1+len(p.Relative) > 4096 {
			return false
		}
		if strings.HasPrefix(root, "/Volume") && strings.Count(root, "/") == 2 && strings.EqualFold(path.Base(root), "homes") {
			return false
		}
	}
	from, to := copyIdentity(p.FromRoot)+"/", copyIdentity(p.ToRoot)+"/"
	return !strings.HasPrefix(from, to) && !strings.HasPrefix(to, from)
}

// Both kinds of missing path match fs.ErrNotExist in App Kit. Only a
// positively missing leaf under a checked directory is safe to create.
func missingPath(err error, code string) bool {
	if err == fs.ErrNotExist {
		return code == "FILE_NOT_FOUND" // in-memory store
	}
	var failure *apiError
	if errors.As(err, &failure) {
		return failure.code == code
	}
	_, got := files.ErrorInfo(err)
	return got == code
}

func (p copyRequest) createParents(r *http.Request, backend copyBackend) error {
	dir := p.ToRoot
	for part := range strings.SplitSeq(path.Dir(p.Relative), "/") {
		dir += "/" + part
		entry, err := backend.Stat(r, dir)
		switch {
		case missingPath(err, "FILE_NOT_FOUND"):
			if err := backend.Mkdir(r, dir); err != nil {
				return err
			}
		case err != nil:
			return err
		case entry == nil || entry.Kind != "directory":
			return copyChanged
		}
	}
	return nil
}

func (p copyRequest) verifyContents(r *http.Request, a *application, source, target string) error {
	select {
	case a.inspections <- struct{}{}:
		defer func() { <-a.inspections }()
	default:
		return &apiError{429, "INSPECT_BUSY"}
	}

	// Keep both handles until both hashes match, then verify that neither
	// file changed during the other read. No preview bytes are retained.
	src, err := a.open(r, source)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := a.open(r, target)
	if err != nil {
		return err
	}
	defer dst.Close()
	for _, check := range []struct {
		file     inputFile
		expected *copySnapshot
	}{{src, p.Source}, {dst, p.Target}} {
		entry := check.file.Entry()
		if !check.expected.matches(&entry) {
			return copyChanged
		}
		actual, err := inspectFile(check.file, false)
		if err != nil {
			return err
		}
		if actual.SHA256 != string(check.expected.SHA256) {
			return copyChanged
		}
	}
	if err := src.Verify(); err != nil {
		return err
	}
	return dst.Verify()
}

func (p copyRequest) execute(r *http.Request, a *application) (bool, error) {
	if !p.valid() {
		return false, copyInvalid
	}
	var backend copyBackend = platformCopy{a.files, a.client}
	if a.dev {
		backend = a.demo
	}
	source, target := p.FromRoot+"/"+p.Relative, p.ToRoot+"/"+p.Relative
	for _, name := range []string{copyIdentity(source), copyIdentity(target)} {
		if _, busy := copyInProgress.LoadOrStore(name, true); busy {
			return false, copyChanged
		}
		defer copyInProgress.Delete(name)
	}

	// Recheck both files after any parent creation. TOS does not provide a
	// conditional overwrite primitive, so another client can still race the
	// final check. New copies always use skip-on-conflict at the platform.
	for attempt := range 2 {
		src, err := backend.Stat(r, source)
		if err != nil {
			if missingPath(err, "FILE_NOT_FOUND") || missingPath(err, "FILE_DIRECTORY_NOT_FOUND") {
				return false, copyChanged
			}
			return false, err
		}
		if !p.Source.matches(src) {
			return false, copyChanged
		}
		dst, err := backend.Stat(r, target)
		if attempt == 0 && !p.Overwrite && strings.Contains(p.Relative, "/") && missingPath(err, "FILE_DIRECTORY_NOT_FOUND") {
			if err := p.createParents(r, backend); err != nil {
				return false, err
			}
			continue
		}
		if err != nil && !missingPath(err, "FILE_NOT_FOUND") {
			return false, err
		}
		if p.Overwrite {
			if err != nil || !p.Target.matches(dst) {
				return false, copyChanged
			}
		} else if err == nil {
			return false, copyChanged
		}
		break
	}

	if p.Source.SHA256 != "" {
		if err := p.verifyContents(r, a, source, target); err != nil {
			return false, err
		}
	}
	queued, err := backend.Copy(r, source, path.Dir(target), p.Overwrite)
	if err != nil || queued {
		return queued, err
	}
	// An empty task ID signals synchronous completion. Confirm that at least
	// the expected file and length are visible before reporting success.
	entry, err := backend.Stat(r, target)
	if err != nil || entry == nil || entry.Kind != "file" || entry.Size == nil || *entry.Size != *p.Source.Size {
		return false, copyUnconfirmed
	}
	return false, nil
}
