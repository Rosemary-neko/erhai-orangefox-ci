// erhai-tile: prepare tile pictures for the OrangeFox right-pane tiles.
//
// Usage:
//
//	erhai-tile -src IN -tile N -skin 0|1|2
//	erhai-tile -rebuild -skin 0|1|2
//
// It decodes the picked PNG/JPG, centre-crops it to the tile's aspect ratio,
// resizes it to the exact tile size and writes the result to the fixed slot
// /sdcard/Fox/tiles/tileN.png. The source path is remembered in tileN.src so
// that -rebuild can regenerate every tile after the skin changes.
//
// Skins: 0 = solid colour (pictures removed), 1 = picture strip on top
// (tile width x 288), 2 = full-bleed picture (tile width x tile height).
// From a single source it always writes both variants: tileN.png (full bleed,
// the historical name so already-picked tiles keep working) and tileN_s.png
// (top strip), so the theme can switch skins with a plain variable change and
// no command has to run while the UI reloads.
package main

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

const tileDir = "/sdcard/Fox/tiles"

// wide tiles are 1184x448, square ones 448x448 (matches the theme layout).
func tileSize(tile int) (w, h int) {
	switch tile {
	case 1, 6, 7:
		return 1184, 448
	default:
		return 448, 448
	}
}

func main() {
	src := flag.String("src", "", "source image (png/jpg)")
	dst := flag.String("dst", "", "destination png (default: tile slot)")
	w := flag.Int("w", 0, "override target width")
	h := flag.Int("h", 0, "override target height")
	tile := flag.Int("tile", 0, "tile number 1..9")
	skin := flag.Int("skin", 1, "0 solid, 1 strip, 2 full")
	rebuild := flag.Bool("rebuild", false, "regenerate all tiles from their .src")
	flag.Parse()

	var err error
	if *rebuild {
		err = rebuildAll(*skin, *dst)
	} else {
		err = buildOne(*src, *dst, *tile, *skin, *w, *h)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "erhai-tile: %v\n", err)
		os.Exit(1)
	}
}

func buildOne(src, dst string, tile, skin, w, h int) error {
	if src == "" {
		return errors.New("missing -src")
	}
	if dst == "" {
		if tile < 1 || tile > 9 {
			return errors.New("need -tile 1..9 or -dst")
		}
		dst = fmt.Sprintf("%s/tile%d.png", tileDir, tile)
	}
	if skin < 0 || skin > 2 {
		return errors.New("skin must be 0, 1 or 2")
	}
	if skin == 0 {
		// solid colour: drop every picture variant
		os.Remove(dst)
		if tile >= 1 && tile <= 9 {
			os.Remove(fmt.Sprintf("%s/tile%d_s.png", tileDir, tile))
			os.WriteFile(fmt.Sprintf("%s/tile%d.src", tileDir, tile), []byte(src), 0644)
		}
		return nil
	}
	if tile >= 1 && tile <= 9 && w == 0 && h == 0 {
		w, h = tileSize(tile)
	}
	if w == 0 || h == 0 {
		if tile >= 1 && tile <= 9 {
			w, h = tileSize(tile)
		}
	}
	if w <= 0 || h <= 0 {
		return errors.New("need positive -w/-h or -tile")
	}
	img, err := decode(src)
	if err != nil {
		return err
	}

	// Full-bleed variant (skin 2): whole tile, rounded on all four corners.
	full := coverCrop(img, w, h)
	roundCorners(full, 32, true, true)
	if err := writePNG(dst, full); err != nil {
		return err
	}

	// Top-strip variant (skin 1): the PNG has the tile's full size so the
	// rounded card corners stay intact; rows below the strip are transparent,
	// letting the card background and captions show through.
	if tile >= 1 && tile <= 9 {
		stripH := 288
		if stripH > h {
			stripH = h
		}
		strip := coverCrop(img, w, stripH)
		canvas := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(canvas, image.Rect(0, 0, w, stripH), strip, image.Point{}, draw.Src)
		roundCorners(canvas, 32, true, false)
		if err := writePNG(fmt.Sprintf("%s/tile%d_s.png", tileDir, tile), canvas); err != nil {
			return err
		}
		os.WriteFile(fmt.Sprintf("%s/tile%d.src", tileDir, tile), []byte(src), 0644)
	}
	fmt.Printf("erhai-tile: %s -> %s (%dx%d, both skins)\n", src, dst, w, h)
	return nil
}

func writePNG(dst string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	of, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err := png.Encode(of, img); err != nil {
		of.Close()
		os.Remove(tmp)
		return err
	}
	if err := of.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

func rebuildAll(skin int, dst string) error {
	var firstErr error
	for tile := 1; tile <= 9; tile++ {
		srcFile := fmt.Sprintf("%s/tile%d.src", tileDir, tile)
		b, err := os.ReadFile(srcFile)
		if err != nil {
			continue // never picked
		}
		src := strings.TrimSpace(string(b))
		if src == "" {
			continue
		}
		target := dst
		if target == "" {
			target = fmt.Sprintf("%s/tile%d.png", tileDir, tile)
		}
		if err := buildOne(src, target, tile, skin, 0, 0); err != nil {
			fmt.Fprintf(os.Stderr, "erhai-tile: tile%d: %v\n", tile, err)
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	// One-shot migration marker: the theme asks for this rebuild once (until
	// the marker exists) so already picked tiles get their second variant.
	if firstErr == nil {
		_ = os.MkdirAll(tileDir, 0755)
		_ = os.WriteFile(filepath.Join(tileDir, ".variants2"), []byte("1\n"), 0644)
	}
	return firstErr
}

func decode(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	return img, nil
}

// coverCrop scales img so it fills w x h (aspect preserved) and centre-crops.
func coverCrop(img image.Image, w, h int) *image.RGBA {
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return image.NewRGBA(image.Rect(0, 0, w, h))
	}

	srcAspect := float64(sw) / float64(sh)
	dstAspect := float64(w) / float64(h)
	cx0, cy0, cx1, cy1 := 0.0, 0.0, float64(sw), float64(sh)
	if srcAspect > dstAspect {
		nw := float64(sh) * dstAspect
		off := (float64(sw) - nw) / 2
		cx0, cx1 = off, off+nw
	} else if srcAspect < dstAspect {
		nh := float64(sw) / dstAspect
		off := (float64(sh) - nh) / 2
		cy0, cy1 = off, off+nh
	}

	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	sx := (cx1 - cx0) / float64(w)
	sy := (cy1 - cy0) / float64(h)

	for y := 0; y < h; y++ {
		fy := cy0 + (float64(y)+0.5)*sy - 0.5
		y0 := int(fy)
		if y0 < 0 {
			y0 = 0
		}
		y1 := y0 + 1
		if y1 >= sh {
			y1 = sh - 1
		}
		ty := fy - float64(y0)
		if ty < 0 {
			ty = 0
		}
		for x := 0; x < w; x++ {
			fx := cx0 + (float64(x)+0.5)*sx - 0.5
			x0 := int(fx)
			if x0 < 0 {
				x0 = 0
			}
			x1 := x0 + 1
			if x1 >= sw {
				x1 = sw - 1
			}
			tx := fx - float64(x0)
			if tx < 0 {
				tx = 0
			}
			c00 := toRGBA(img.At(b.Min.X+x0, b.Min.Y+y0))
			c10 := toRGBA(img.At(b.Min.X+x1, b.Min.Y+y0))
			c01 := toRGBA(img.At(b.Min.X+x0, b.Min.Y+y1))
			c11 := toRGBA(img.At(b.Min.X+x1, b.Min.Y+y1))
			r := lerp(lerp(float64(c00.R), float64(c10.R), tx), lerp(float64(c01.R), float64(c11.R), tx), ty)
			g := lerp(lerp(float64(c00.G), float64(c10.G), tx), lerp(float64(c01.G), float64(c11.G), tx), ty)
			bl := lerp(lerp(float64(c00.B), float64(c10.B), tx), lerp(float64(c01.B), float64(c11.B), tx), ty)
			dst.SetRGBA(x, y, color.RGBA{R: uint8(r + 0.5), G: uint8(g + 0.5), B: uint8(bl + 0.5), A: 255})
		}
	}
	return dst
}

// roundCorners clears the pixels outside a rounded rectangle of radius r.
// top rounds the two upper corners, bottom the two lower ones.
func roundCorners(img *image.RGBA, r int, top, bottom bool) {
	if r <= 0 {
		return
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if 2*r > w {
		r = w / 2
	}
	if 2*r > h {
		r = h / 2
	}
	if r <= 0 {
		return
	}
	clear := func(x, y int) { img.SetRGBA(x, y, color.RGBA{}) }
	if top {
		for y := 0; y < r; y++ {
			for x := 0; x < r; x++ {
				dx := float64(r - x - 1)
				dy := float64(r - y - 1)
				if dx*dx+dy*dy > float64(r*r) {
					clear(x, y)
					clear(w-1-x, y)
				}
			}
		}
	}
	if bottom {
		for y := 0; y < r; y++ {
			for x := 0; x < r; x++ {
				dx := float64(r - x - 1)
				dy := float64(r - y - 1)
				if dx*dx+dy*dy > float64(r*r) {
					clear(x, h-1-y)
					clear(w-1-x, h-1-y)
				}
			}
		}
	}
}

func toRGBA(c color.Color) color.RGBA {
	switch v := c.(type) {
	case color.RGBA:
		return v
	case color.NRGBA:
		return color.RGBA{R: v.R, G: v.G, B: v.B, A: 255}
	}
	r, g, b, _ := c.RGBA()
	return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }
