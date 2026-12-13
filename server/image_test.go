package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/gif"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestImagePairPreview(t *testing.T) {
	d := &demoStore{nodes: map[string]*demoNode{}}
	art := demoArtwork()
	d.addFile("/left.bin", "", art.current)
	d.addFile("/right.png", "", art.cover)
	app := application{dev: true, demo: d, inspections: make(chan struct{}, 1)}
	inspect := func(preview string) map[string]inspection {
		t.Helper()
		body := `{"left":"/left.bin","right":"/right.png","preview":` + preview + `}`
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("POST", "http://127.0.0.1:18947/api/inspect", strings.NewReader(body)))
		var result map[string]inspection
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatalf("unreadable response, status %d", w.Code)
		}
		return result
	}
	hashes := inspect("false")
	previews := inspect("true")
	for side, format := range map[string]string{"left": "png", "right": "jpeg"} {
		a, b := hashes[side], previews[side]
		if a.Image != nil || a.SHA256 != b.SHA256 || b.Text != nil || b.Image == nil || b.Image.MIME != "image/"+format || b.Image.Width != 800 || b.Image.Height != 450 {
			t.Fatalf("unexpected preview metadata on %s", side)
		}
		_, kind, err := image.Decode(bytes.NewReader(b.Image.Base64))
		if err != nil || kind != format {
			t.Fatalf("invalid preview on %s: %s %v", side, kind, err)
		}
	}
	d.addFile("/right.png", "", `<svg xmlns="http://www.w3.org/2000/svg"></svg>`)
	mixed := inspect("true")
	if mixed["left"].Image != nil || mixed["right"].Image != nil {
		t.Fatal("mixed pairs must not render SVG or return a partial image pair")
	}
}

func TestGIFPreviewKeepsFirstFrameOnly(t *testing.T) {
	first := image.NewPaletted(image.Rect(2, 1, 4, 3), color.Palette{color.Black, color.White})
	second := image.NewPaletted(first.Rect, first.Palette)
	second.SetColorIndex(2, 1, 1)
	var data bytes.Buffer
	if err := gif.EncodeAll(&data, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{5, 5}, Config: image.Config{Width: 7, Height: 5}}); err != nil {
		t.Fatal(err)
	}
	preview, _ := previewImage(data.Bytes())
	if preview == nil || preview.MIME != "image/gif" {
		t.Fatal("missing GIF preview")
	}
	decoded, err := gif.DecodeAll(bytes.NewReader(preview.Base64))
	if err != nil || len(decoded.Image) != 1 || decoded.Image[0].Bounds() != first.Rect || decoded.Image[0].ColorIndexAt(2, 1) != 0 || decoded.Config.Width != 7 || decoded.Config.Height != 5 {
		t.Fatalf("wrong first frame or logical screen: %v", err)
	}
	// Inflate only the declared canvas, keeping a real, tiny frame inside it.
	binary.LittleEndian.PutUint16(data.Bytes()[6:], 4000)
	binary.LittleEndian.PutUint16(data.Bytes()[8:], 4001)
	if picture, _ := previewImage(data.Bytes()); picture != nil {
		t.Fatal("oversized canvas accepted")
	}
}

func TestOversizedImageStillHasDigest(t *testing.T) {
	d := &demoStore{nodes: map[string]*demoNode{}}
	d.addFile("/huge.png", "", demoArtwork().mark+strings.Repeat("x", 8<<20))
	f, err := d.open("/huge.png")
	if err != nil {
		t.Fatal(err)
	}
	result, err := inspectFile(f, true)
	if err != nil || len(result.SHA256) != 64 || result.Image != nil || result.Text != nil {
		t.Fatalf("expected hash only: %v", err)
	}
}
