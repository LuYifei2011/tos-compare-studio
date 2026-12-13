package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
)

const (
	imageByteLimit  = 8 << 20
	imagePixelLimit = 16_000_000
	imageEdgeLimit  = 16_384
)

type imagePreview struct {
	MIME   string `json:"mime"`
	Base64 []byte `json:"base64"` // encoding/json encodes byte slices directly.
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// The boolean distinguishes unsupported or broken images from plain text.
// PNG/JPEG retain the original compressed bytes, color profile and EXIF.
func previewImage(data []byte) (*imagePreview, bool) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if format == "" {
		return nil, false
	}
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > imageEdgeLimit || cfg.Height > imageEdgeLimit || cfg.Width*cfg.Height > imagePixelLimit {
		return nil, true
	}
	switch format {
	case "png":
		if !staticPNG(data) {
			return nil, true
		}
	case "jpeg":
		if !bytes.Contains(data, []byte{0xff, 0xd9}) {
			return nil, true
		}
	case "gif":
		// Decode only one frame, no matter how many the animation contains.
		// EncodeAll preserves its offset within the logical screen.
		frame, err := gif.Decode(bytes.NewReader(data))
		paletted, ok := frame.(*image.Paletted)
		if err != nil || !ok || frame.Bounds().Empty() {
			return nil, true
		}
		var out bytes.Buffer
		still := gif.GIF{Image: []*image.Paletted{paletted}, Delay: []int{0}, Config: cfg}
		if gif.EncodeAll(&out, &still) != nil || out.Len() > imageByteLimit {
			return nil, true
		}
		data = out.Bytes()
	default:
		return nil, true
	}
	return &imagePreview{MIME: "image/" + format, Base64: data, Width: cfg.Width, Height: cfg.Height}, true
}

// DecodeConfig validates the header. Reject truncated containers and APNG,
// which would otherwise animate during pixel comparison in the browser.
func staticPNG(data []byte) bool {
	if len(data) < 8 {
		return false
	}
	data = data[8:]
	havePixels := false
	for len(data) >= 12 {
		n := int(binary.BigEndian.Uint32(data))
		if n > len(data)-12 {
			return false
		}
		switch string(data[4:8]) {
		case "acTL":
			return false
		case "IDAT":
			havePixels = true
		case "IEND":
			return havePixels && n == 0
		}
		data = data[12+n:]
	}
	return false
}
