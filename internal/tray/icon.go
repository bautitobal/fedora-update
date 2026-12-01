package tray

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
)

// Icon is original artwork: a blue update badge with a white f. The red arrow
// is baked into the attention icon, so hosts need no overlay support.
func Icon(attention bool) *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, 64, 64))
	blue := color.RGBA{60, 110, 180, 255}
	white := color.RGBA{255, 255, 255, 255}
	for y := 3; y < 61; y++ {
		for x := 3; x < 61; x++ {
			dx, dy := x-32, y-32
			if dx*dx+dy*dy < 29*29 {
				im.Set(x, y, blue)
			}
		}
	}
	rect := func(x, y, w, h int, c color.Color) {
		draw.Draw(im, image.Rect(x, y, x+w, y+h), &image.Uniform{c}, image.Point{}, draw.Src)
	}
	rect(26, 23, 8, 31, white)
	rect(18, 28, 26, 7, white)
	rect(30, 14, 15, 8, white)
	rect(26, 18, 8, 8, white)
	if attention {
		red := color.RGBA{234, 55, 64, 255}
		dark := color.RGBA{30, 37, 49, 255}
		rect(45, 31, 14, 20, dark)
		rect(48, 33, 8, 20, red)
		for y := 0; y < 14; y++ {
			for x := 38 + y; x < 65-y; x++ {
				if x < 64 {
					im.Set(x, 47+y, dark)
				}
			}
		}
		for y := 0; y < 11; y++ {
			for x := 41 + y; x < 62-y; x++ {
				im.Set(x, 48+y, red)
			}
		}
	}
	return im
}
func iconARGB(attention bool) []byte {
	im := Icon(attention)
	b := make([]byte, 64*64*4)
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			c := im.RGBAAt(x, y)
			i := (y*64 + x) * 4
			b[i] = c.A
			b[i+1] = c.R
			b[i+2] = c.G
			b[i+3] = c.B
		}
	}
	return b
}
func WriteIcon(out io.Writer, attention bool) error { return png.Encode(out, Icon(attention)) }
