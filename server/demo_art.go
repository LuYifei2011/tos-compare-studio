package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"sort"
	"sync"
)

// Draw the fictional project's assets once in memory. Both editions share
// a coastline, with the sun and sailboat moving between the two prints.
type demoArt struct{ current, previous, cover, mark string }

var demoArtwork = sync.OnceValue(func() demoArt {
	current, previous := coast(true), coast(false)
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, previous, nil); err != nil {
		panic(err)
	}
	icon := newPrint(128, 128)
	icon.ellipse(0x134667, 64, 64, 64, 64)
	icon.ellipse(0xffbe78, 64, 53, 30, 30)
	icon.ellipse(0x134667, 64, 89, 55, 24)
	icon.ellipse(0x5bc4c6, 64, 83, 44, 10)
	icon.ellipse(0x134667, 64, 90, 46, 9)
	icon.ellipse(0xfff4d7, 64, 99, 25, 4)
	return demoArt{encodePrint(current), encodePrint(previous), jpg.String(), encodePrint(icon.finish())}
})

func encodePrint(m image.Image) string {
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		panic(err)
	}
	return b.String()
}

// Supersample flat silhouettes, then average each 2×2 cell for smooth edges.
type artPrint struct{ *image.RGBA }

func newPrint(w, h int) artPrint { return artPrint{image.NewRGBA(image.Rect(0, 0, 2*w, 2*h))} }
func (p artPrint) finish() image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, p.Rect.Dx()/2, p.Rect.Dy()/2))
	for y := range dst.Rect.Dy() {
		for x := range dst.Rect.Dx() {
			i, j := p.PixOffset(2*x, 2*y), dst.PixOffset(x, y)
			for c := range 4 {
				k := i + c
				dst.Pix[j+c] = uint8((int(p.Pix[k]) + int(p.Pix[k+4]) + int(p.Pix[k+p.Stride]) + int(p.Pix[k+p.Stride+4])) / 4)
			}
		}
	}
	return dst
}

func (p artPrint) span(rgb int, y, from, to int) {
	c := color.RGBA{uint8(rgb >> 16), uint8(rgb >> 8), uint8(rgb), 255}
	draw.Draw(p.RGBA, image.Rect(from, y, to, y+1), image.NewUniform(c), image.Point{}, draw.Src)
}
func (p artPrint) ellipse(rgb, x, y, rx, ry int) {
	for j := -2 * ry; j < 2*ry; j++ {
		t := (float64(j) + .5) / float64(2*ry)
		dx := int(math.Round(float64(2*rx) * math.Sqrt(1-t*t)))
		p.span(rgb, 2*y+j, 2*x-dx, 2*x+dx)
	}
}
func (p artPrint) polygon(rgb int, xy ...int) {
	top, bottom := xy[1], xy[1]
	for i := 1; i < len(xy); i += 2 {
		top = min(top, xy[i])
		bottom = max(bottom, xy[i])
	}
	xs := make([]int, 0, len(xy)/2)
	for y := 2 * top; y < 2*bottom; y++ {
		xs = xs[:0]
		prev := len(xy) - 2
		for i := 0; i < len(xy); i += 2 {
			x1, y1, x2, y2 := 2*xy[prev], 2*xy[prev+1], 2*xy[i], 2*xy[i+1]
			if (y1 > y) != (y2 > y) {
				xs = append(xs, x1+(y-y1)*(x2-x1)/(y2-y1))
			}
			prev = i
		}
		sort.Ints(xs)
		for i := 1; i < len(xs); i += 2 {
			p.span(rgb, y, xs[i-1], xs[i])
		}
	}
}

func coast(current bool) image.Image {
	p := newPrint(800, 450)
	const ink = 0x122f4a
	const ivory = 0xfff4d4
	sunX, sunY, boat := 497, 141, 540
	if current {
		sunX, sunY, boat = 548, 117, 612
	}
	// Bands of evening sky and water.
	for y := range 450 {
		var r, g, b int
		switch {
		case y < 138:
			r, g, b = 117+125*y/138, 121+31*y/138, 183-49*y/138
		case y < 235:
			t := y - 138
			r, g, b = 242+13*t/97, 152+69*t/97, 134+21*t/97
		default:
			t := y - 235
			r, g, b = 90-65*t/215, 178-102*t/215, 180-68*t/215
		}
		for j := range 2 {
			p.span(r<<16|g<<8|b, 2*y+j, 0, 1600)
		}
	}
	p.ellipse(0xffedb6, sunX, sunY, 63, 63)
	for _, c := range [][3]int{{18, 102, 106}, {221, 117, 57}, {740, 65, 145}, {587, 157, 108}, {364, 186, 87}} {
		x, y, w := c[0], c[1], c[2]
		p.ellipse(0xffd0a5, x, y, w, 3)
		p.ellipse(0xffd0a5, x+w/4, y-4, w/3, 6)
		p.ellipse(0xffd0a5, x-w/4, y+9, w/4, 1)
	}
	// Distant headlands and their reflections.
	p.polygon(0xc18588, 0, 126, 116, 148, 154, 146, 193, 164, 295, 182, 322, 197, 393, 214, 422, 234, 0, 234)
	p.polygon(0x9d768b, 800, 124, 749, 137, 727, 152, 687, 158, 649, 186, 601, 197, 546, 235, 800, 235)
	p.polygon(0x576b8b, 800, 178, 748, 181, 690, 208, 655, 209, 602, 235, 800, 235)
	p.polygon(0x46798c, 0, 145, 179, 179, 230, 203, 257, 211, 352, 235, 0, 235)
	p.ellipse(0x82cbbe, 495, 241, 176, 2)
	for i := range 32 {
		y := 238 + i*4 + i*i/15
		x := sunX + int(15*math.Sin(float64(i)*5.7))
		p.ellipse(0xffcf93, x, y, 46-i+int(13*math.Cos(float64(i)*2)), 1+i%2)
		if i%3 == 0 {
			p.ellipse(ivory, x+17, y, 13, 1)
		}
	}
	for i := range 42 {
		x, y := (i*149)%820, 250+(i*193)%192
		p.ellipse(0x73bbbd, x, y, 9+i%29, 1)
	}
	// A striped lighthouse on the nearer cliff.
	p.polygon(ivory, 113, 97, 139, 97, 151, 211, 102, 211)
	p.polygon(0xf2bf92, 131, 97, 139, 97, 151, 211, 134, 211)
	p.polygon(0xde6756, 110, 126, 142, 126, 145, 149, 108, 149)
	p.polygon(0xde6756, 106, 172, 147, 172, 149, 192, 104, 192)
	p.polygon(ink, 105, 96, 147, 96, 143, 103, 109, 103)
	p.polygon(ink, 113, 96, 113, 76, 139, 76, 139, 96)
	p.polygon(0xffdd7b, 117, 80, 135, 80, 135, 93, 117, 93)
	p.polygon(ink, 106, 77, 126, 62, 146, 77)
	p.polygon(ink, 123, 114, 123, 105, 129, 105, 129, 114)
	p.polygon(ink, 123, 154, 129, 154, 129, 165, 123, 165)
	p.polygon(0x174c67, 0, 155, 90, 183, 146, 194, 186, 217, 230, 226, 243, 246, 294, 252, 328, 272, 0, 272)
	p.polygon(0x24667a, 134, 200, 186, 217, 230, 226, 243, 246, 210, 240, 181, 251, 173, 221)
	p.polygon(ink, 0, 171, 82, 191, 113, 237, 173, 247, 201, 281, 284, 292, 315, 314, 0, 314)
	p.ellipse(0x86c9bf, 170, 315, 175, 3)
	// Sail and hull.
	p.ellipse(0x266781, boat, 310, 55, 2)
	p.polygon(ink, boat-45, 294, boat+48, 294, boat+35, 306, boat-30, 306)
	p.polygon(ivory, boat-5, 208, boat-5, 289, boat-41, 289)
	p.polygon(0xf8ae78, boat-1, 226, boat+39, 289, boat-1, 289)
	p.polygon(ink, boat-5, 200, boat-2, 200, boat-2, 296, boat-5, 296)
	p.polygon(0xe65f45, boat-3, 201, boat+13, 205, boat-3, 209)
	// A curving surf line and rocky foreground.
	p.polygon(0xffc28b, 800, 349, 736, 351, 605, 379, 526, 405, 358, 432, 239, 450, 800, 450)
	p.polygon(ivory, 800, 348, 728, 350, 612, 374, 523, 401, 367, 424, 220, 450, 267, 450, 390, 430, 538, 405, 624, 378, 728, 355, 800, 351)
	p.polygon(0x16607a, 0, 366, 69, 357, 160, 381, 212, 418, 348, 450, 0, 450)
	p.polygon(ink, 0, 363, 86, 380, 123, 410, 225, 444, 238, 450, 0, 450)
	for _, v := range [][2]int{{303, 85}, {338, 64}, {367, 98}} {
		x, y := v[0], v[1]
		p.polygon(ink, x-13, y-5, x-5, y-4, x, y, x+6, y-6, x+15, y-7, x+7, y-3, x, y+4, x-6, y-1)
	}
	return p.finish()
}
