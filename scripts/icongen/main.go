// Command icongen draws the Policy Watch pixel logo as build/appicon.png
// and the installer's welcome-page art as
// build/windows/installer/resources/wizard.bmp.
// Run from the repository root: go run ./scripts/icongen
// (Wails makes build/windows/icon.ico from appicon.png when the .ico is
// missing, so delete the .ico after changing the logo.)
package main

import (
	"bufio"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
)

// The mark: a pixel capitol dome. o = light orange, O = orange, B = brown.
var mark = []string{
	"................",
	"................",
	".......oo.......",
	"......OOOO......",
	"......OBBO......",
	"....OOOOOOOO....",
	"...oOOOOOOOOO...",
	"..oOOOOOOOOOOO..",
	"..oOOOOOOOOOOO..",
	".BBBBBBBBBBBBBB.",
	"..O.O.O..O.O.O..",
	"..O.O.O..O.O.O..",
	"..O.O.O..O.O.O..",
	".OOOOOOOOOOOOOO.",
	"BBBBBBBBBBBBBBBB",
	"................",
}

var palette = map[byte]color.RGBA{
	'o': {0xF4, 0xA2, 0x61, 0xFF},
	'O': {0xE8, 0x74, 0x2A, 0xFF},
	'B': {0x8A, 0x55, 0x30, 0xFF},
}

func main() {
	appIcon()
	wizard()
}

func appIcon() {
	const size = 1024
	bg := color.RGBA{0x1D, 0x1A, 0x17, 0xFF}
	edge := color.RGBA{0x3A, 0x34, 0x2E, 0xFF}
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	const margin, radius = 72, 180
	inside := func(x, y, m, r int) bool {
		lo, hi := m, size-m
		if x < lo || y < lo || x >= hi || y >= hi {
			return false
		}
		cx, cy := x, y
		switch {
		case x < lo+r:
			cx = lo + r
		case x >= hi-r:
			cx = hi - r - 1
		}
		switch {
		case y < lo+r:
			cy = lo + r
		case y >= hi-r:
			cy = hi - r - 1
		}
		dx, dy := x-cx, y-cy
		return dx*dx+dy*dy <= r*r
	}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			switch {
			case inside(x, y, margin+8, radius-8):
				img.SetRGBA(x, y, bg)
			case inside(x, y, margin, radius):
				img.SetRGBA(x, y, edge)
			}
		}
	}
	const cell = 44
	off := (size - cell*16) / 2
	for r, row := range mark {
		for c := 0; c < len(row); c++ {
			col, ok := palette[row[c]]
			if !ok {
				continue
			}
			for y := 0; y < cell; y++ {
				for x := 0; x < cell; x++ {
					img.SetRGBA(off+c*cell+x, off+r*cell+y+cell/2, col)
				}
			}
		}
	}
	f, err := os.Create("build/appicon.png")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
}

// drawMark paints the pixel mark with its top-left corner at (x0, y0).
func drawMark(img *image.RGBA, x0, y0, cell int) {
	for r, row := range mark {
		for c := 0; c < len(row); c++ {
			col, ok := palette[row[c]]
			if !ok {
				continue
			}
			for y := 0; y < cell; y++ {
				for x := 0; x < cell; x++ {
					img.SetRGBA(x0+c*cell+x, y0+r*cell+y, col)
				}
			}
		}
	}
}

// wizard draws the 164x314 picture on the installer's welcome and finish
// pages: the mark on charcoal with thin engraved rays and an orange rule.
func wizard() {
	const w, h = 164, 314
	bg := color.RGBA{0x1D, 0x1A, 0x17, 0xFF}
	ray := color.RGBA{0x2E, 0x29, 0x25, 0xFF}
	rule := color.RGBA{0xE8, 0x74, 0x2A, 0xFF}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	const cell = 6
	mx, my := (w-16*cell)/2, 92
	cx, cy := float64(mx+8*cell), float64(my+6*cell)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, bg)
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			d := math.Hypot(dx, dy)
			if d < 78 || y > 250 {
				continue
			}
			// a ray every 5 degrees, one pixel wide at any distance
			a := math.Atan2(dy, dx) * 180 / math.Pi
			k := math.Round(a/5) * 5
			if math.Abs(a-k)*math.Pi/180*d < 0.55 {
				img.SetRGBA(x, y, ray)
			}
		}
	}
	drawMark(img, mx, my, cell)
	for y := 268; y < 271; y++ {
		for x := 24; x < w-24; x++ {
			img.SetRGBA(x, y, rule)
		}
	}
	out := filepath.Join("build", "windows", "installer", "resources", "wizard.bmp")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		log.Fatal(err)
	}
	if err := writeBMP(out, img); err != nil {
		log.Fatal(err)
	}
}

// writeBMP saves a 24-bit uncompressed BMP, the format NSIS expects.
func writeBMP(path string, img *image.RGBA) error {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	stride := (w*3 + 3) &^ 3
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	bw := bufio.NewWriter(f)
	le := binary.LittleEndian
	hdr := make([]byte, 54)
	copy(hdr, "BM")
	le.PutUint32(hdr[2:], uint32(54+stride*h))
	le.PutUint32(hdr[10:], 54)
	le.PutUint32(hdr[14:], 40)
	le.PutUint32(hdr[18:], uint32(w))
	le.PutUint32(hdr[22:], uint32(h))
	le.PutUint16(hdr[26:], 1)
	le.PutUint16(hdr[28:], 24)
	le.PutUint32(hdr[34:], uint32(stride*h))
	le.PutUint32(hdr[38:], 2835)
	le.PutUint32(hdr[42:], 2835)
	bw.Write(hdr)
	row := make([]byte, stride)
	for y := h - 1; y >= 0; y-- {
		for x := 0; x < w; x++ {
			c := img.RGBAAt(b.Min.X+x, b.Min.Y+y)
			row[x*3], row[x*3+1], row[x*3+2] = c.B, c.G, c.R
		}
		bw.Write(row)
	}
	return bw.Flush()
}
