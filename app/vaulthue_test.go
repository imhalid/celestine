package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

// TestPictureColor: a picture takes the color most of it is, bright enough for the wave; a gray one and what is no
// picture have none of their own.
func TestPictureColor(t *testing.T) {
	picture := func(fill func(x, y int) color.RGBA) []byte {
		img := image.NewRGBA(image.Rect(0, 0, 40, 30))
		for y := range 30 {
			for x := range 40 {
				img.Set(x, y, fill(x, y))
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	// mostly a dark green, a little white
	green := picture(func(x, y int) color.RGBA {
		if x < 6 {
			return color.RGBA{255, 255, 255, 255}
		}
		return color.RGBA{20, 110, 40, 255}
	})
	c, ok := pictureColor(green)
	if !ok || c.G <= c.R || c.G <= c.B || c.G < 200 {
		t.Fatalf("a green picture's color is %+v, %v", c, ok)
	}
	gray := picture(func(x, y int) color.RGBA { v := uint8(40 + x*4); return color.RGBA{v, v, v, 255} })
	if c, ok := pictureColor(gray); ok {
		t.Fatalf("a gray picture has the color %+v", c)
	}
	if _, ok := pictureColor([]byte("hello")); ok {
		t.Fatal("what is no picture has a color")
	}
}
