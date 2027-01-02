// erhai-tile: prepare tile pictures for the OrangeFox right-pane tiles.
//
// Usage:
//
//	erhai-tile -src IN -tile N [-skin 0|1|2] [-size 0|1|2]
//	erhai-tile -tile N -size 0|1|2
//	erhai-tile -rebuild [-skin 0|1|2]
//
// It decodes the picked PNG/JPG, centre-crops it to the tile's aspect ratio,
// resizes it to the exact tile size and writes the result to the fixed slot
// /sdcard/Fox/tiles/tileN.png. The source path is remembered in tileN.src so
// that -rebuild can regenerate every tile after the skin changes.
//
// Tile sizes (tile_size1..tile_size9 in the theme, mirrored in tileN.size):
//
//	0 = square 448x448, 1 = wide 1184x448, 2 = tall 448x720
//
// Resolution order for the target size: -w/-h, then -size, then the recorded
// tileN.size, then the historical layout (tiles 1/6/7 wide, rest square).
//
// From a single source it always writes both picture variants, whatever the
// skin: tileN.png (full bleed, the historical name so already-picked tiles keep
// working) and tileN_s.png (top 288px strip, rest transparent). That keeps the
// pictures valid for every skin, so switching skin is just a variable change
// and changing a tile's size only has to rebuild that one tile (the theme calls
// `erhai-tile -tile N -size K`, which re-reads tileN.src).
//
// Corners are continuous-curvature (squircle) rounded by default, using the
// same three-bezier construction and 4x4 coverage sampling as the shape
// renderer in patch 0009, so the pictures line up with the card shapes and the
// bottom scrim shapes pixel for pixel. -smooth 0 falls back to circular corners.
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

// var (not const) so the unit tests can point it at a temp directory.
var tileDir = "/sdcard/Fox/tiles"

// cornerRadius matches the radius of the rp_tile_* card shapes.
const cornerRadius = 32

// Tile sizes, matching tile_sizeN in resources/vars.xml.
const (
	sizeSquare = 0 // 448x448
	sizeWide   = 1 // 1184x448
	sizeTall   = 2 // 448x720
)

func sizeDims(size int) (w, h int) {
	switch size {
	case sizeWide:
		return 1184, 448
	case sizeTall:
		return 448, 720
	default:
		return 448, 448
	}
}

// legacyTileSize is the pre-tile_sizeN layout, kept as the fallback for tiles
// that never recorded a tileN.size file: 1/6/7 are wide, everything else is a
// square card.
func legacyTileSize(tile int) (w, h int) {
	switch tile {
	case 1, 6, 7:
		return 1184, 448
	default:
		return 448, 448
	}
}

func sizePath(tile int) string { return fmt.Sprintf("%s/tile%d.size", tileDir, tile) }
func srcPath(tile int) string  { return fmt.Sprintf("%s/tile%d.src", tileDir, tile) }

func readSize(tile int) (int, bool) {
	b, err := os.ReadFile(sizePath(tile))
	if err != nil {
		return 0, false
	}
	switch strings.TrimSpace(string(b)) {
	case "0":
		return sizeSquare, true
	case "1":
		return sizeWide, true
	case "2":
		return sizeTall, true
	}
	return 0, false
}

func writeSize(tile, size int) error {
	if err := os.MkdirAll(tileDir, 0755); err != nil {
		return err
	}
	return os.WriteFile(sizePath(tile), []byte(fmt.Sprintf("%d\n", size)), 0644)
}

// tileDims resolves the target size of a tile: explicit -w/-h first, then
// -size, then the recorded tileN.size, then the legacy layout.
func tileDims(tile, size, w, h int) (int, int) {
	if w > 0 && h > 0 {
		return w, h
	}
	if size >= 0 {
		return sizeDims(size)
	}
	if s, ok := readSize(tile); ok {
		return sizeDims(s)
	}
	return legacyTileSize(tile)
}

func main() {
	src := flag.String("src", "", "source image (png/jpg)")
	dst := flag.String("dst", "", "destination png (default: tile slot)")
	w := flag.Int("w", 0, "override target width")
	h := flag.Int("h", 0, "override target height")
	tile := flag.Int("tile", 0, "tile number 1..9")
	skin := flag.Int("skin", 1, "0 solid, 1 strip, 2 full")
	size := flag.Int("size", -1, "tile size 0 square, 1 wide, 2 tall")
	smooth := flag.Int("smooth", 1, "1 continuous curvature corners, 0 circular")
	rebuild := flag.Bool("rebuild", false, "regenerate all tiles from their .src")
	flag.Parse()

	var err error
	if *rebuild {
		err = rebuildAll(*skin, *dst, *smooth)
	} else {
		err = buildOne(*src, *dst, *tile, *skin, *size, *w, *h, *smooth)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "erhai-tile: %v\n", err)
		os.Exit(1)
	}
}

func buildOne(src, dst string, tile, skin, size, w, h, smooth int) error {
	if skin < 0 || skin > 2 {
		return errors.New("skin must be 0, 1 or 2")
	}
	if size > 2 {
		return errors.New("size must be 0, 1 or 2")
	}
	// Remember the tile size first, even when there is no picture yet: the
	// theme's size buttons call `-tile N -size K` and the picture (if any) is
	// rebuilt right below from tileN.src.
	if tile >= 1 && tile <= 9 && size >= 0 {
		if err := writeSize(tile, size); err != nil {
			return err
		}
	}
	defaultDst := dst == ""
	if defaultDst {
		if tile < 1 || tile > 9 {
			return errors.New("need -tile 1..9 or -dst")
		}
		dst = fmt.Sprintf("%s/tile%d.png", tileDir, tile)
	}
	if src == "" && tile >= 1 && tile <= 9 {
		if b, err := os.ReadFile(srcPath(tile)); err == nil {
			src = strings.TrimSpace(string(b))
		}
	}
	if src == "" {
		if defaultDst {
			// No source picture picked yet: recording the size is enough.
			fmt.Printf("erhai-tile: tile%d: no source picture yet, size recorded\n", tile)
			return nil
		}
		return errors.New("missing -src")
	}

	if tile >= 1 && tile <= 9 {
		tw, th := tileDims(tile, size, w, h)
		w, h = tw, th
	} else if w <= 0 || h <= 0 {
		return errors.New("need positive -w/-h or -tile")
	}

	img, err := decode(src)
	if err != nil {
		return err
	}

	// Full-bleed variant (skin 2): whole tile, rounded on all four corners.
	full := coverCrop(img, w, h)
	roundCorners(full, cornerRadius, true, true, smooth)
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
		roundCorners(canvas, cornerRadius, true, false, smooth)
		if err := writePNG(fmt.Sprintf("%s/tile%d_s.png", tileDir, tile), canvas); err != nil {
			return err
		}
		if err := os.MkdirAll(tileDir, 0755); err != nil {
			return err
		}
		if err := os.WriteFile(srcPath(tile), []byte(src), 0644); err != nil {
			return err
		}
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

func rebuildAll(skin int, dst string, smooth int) error {
	var firstErr error
	for tile := 1; tile <= 9; tile++ {
		b, err := os.ReadFile(srcPath(tile))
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
		// -1 keeps the per-tile size recorded in tileN.size.
		if err := buildOne(src, target, tile, skin, -1, 0, 0, smooth); err != nil {
			fmt.Fprintf(os.Stderr, "erhai-tile: tile%d: %v\n", tile, err)
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	// One-shot migration markers: the theme asks for this rebuild once (until
	// the marker exists) so already picked tiles get their second variant, and
	// again once after the switch to continuous-curvature corners and per-tile
	// sizes (the old pictures had circular corners and the legacy sizes).
	if firstErr == nil {
		_ = os.MkdirAll(tileDir, 0755)
		_ = os.WriteFile(filepath.Join(tileDir, ".variants2"), []byte("1\n"), 0644)
		_ = os.WriteFile(filepath.Join(tileDir, ".tilesize1"), []byte("1\n"), 0644)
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

// >>> corner geometry
//
// This mirrors createShapeInternal() from patches/0009-gui-shape-corners.patch
// (same edge coefficients, same three-bezier corner outline, same 4x4 coverage
// sampling and the same alpha rounding) so the tile pictures and the card /
// scrim shapes end up with identical rounded corners.

const (
	cornerAA        = 4
	cornerAA2       = cornerAA * cornerAA
	cornerCurveSegs = 16
	cornerCurveMax  = 3*cornerCurveSegs + 1
)

// shapeEdge holds the tangent distances of one edge of a corner, in units of
// the corner radius: the corner outline starts `start` radii away from the
// corner point, with two inner control points.
type shapeEdge struct {
	start    float32
	control1 float32
	control2 float32
}

func shapeEdgeCoefficients(length, a, b float32) shapeEdge {
	sum := a + b
	if sum <= 0 {
		return shapeEdge{1.528665, 1.08849, 0.868407}
	}
	if length < 0 {
		length = -length
	}
	ratio := (length - sum) / (sum * 0.528664947)
	if ratio >= 1 {
		return shapeEdge{1.528665, 1.08849, 0.868407}
	}
	t := ratio
	if t < 0 {
		t = 0
	}
	return shapeEdge{
		1.0 + t*0.528664947,
		0.96 + t*0.128490031,
		0.82 + t*0.0484070182,
	}
}

type shapeCorner struct {
	rounded        bool
	ox, oy         float32
	inx, iny       float32
	outx, outy     float32
	a, b           float32
	umax, vmax     float32
	x0, y0, x1, y1 int
	count          int
	pu             [cornerCurveMax]float32
	pv             [cornerCurveMax]float32
}

func shapeCubicAt(t float32, c *[8]float32) (u, v float32) {
	mt := 1 - t
	w0 := mt * mt * mt
	w1 := 3 * mt * mt * t
	w2 := 3 * mt * t * t
	w3 := t * t * t
	u = w0*c[0] + w1*c[2] + w2*c[4] + w3*c[6]
	v = w0*c[1] + w1*c[3] + w2*c[5] + w3*c[7]
	return
}

func shapeFloor(v float32) int {
	i := int(v)
	if float32(i) > v {
		i--
	}
	return i
}

func shapeCeil(v float32) int {
	i := int(v)
	if float32(i) < v {
		i++
	}
	return i
}

func shapeInitCorner(k *shapeCorner, rounded bool, ox, oy, inx, iny, outx, outy, rx, ry float32,
	before, after shapeEdge, smooth bool) {
	k.rounded = rounded
	k.ox, k.oy = ox, oy
	k.inx, k.iny = inx, iny
	k.outx, k.outy = outx, outy
	if inx == 0 {
		k.a = ry
	} else {
		k.a = rx
	}
	if outx == 0 {
		k.b = ry
	} else {
		k.b = rx
	}
	k.umax, k.vmax = 0, 0
	k.count = 0
	k.x1, k.y1 = -1, -1
	if !rounded || k.a <= 0 || k.b <= 0 {
		return
	}

	var cu, cv [cornerCurveMax]float32
	n := 0
	if smooth {
		const (
			small   float32 = 0.0749114
			large   float32 = 0.631494
			middle1 float32 = 0.16906
			middle2 float32 = 0.372824
		)
		seg := [3][8]float32{
			{before.start, 0, before.control1, 0, before.control2, 0, large, small},
			{large, small, middle2, middle1, middle1, middle2, small, large},
			{small, large, 0, after.control2, 0, after.control1, 0, after.start},
		}
		k.umax = before.start
		k.vmax = after.start
		for s := 0; s < 3; s++ {
			start := 1
			if s == 0 {
				start = 0
			}
			for i := start; i <= cornerCurveSegs && n < cornerCurveMax; i++ {
				t := float32(i) / float32(cornerCurveSegs)
				cu[n], cv[n] = shapeCubicAt(t, &seg[s])
				n++
			}
		}
	} else {
		const kk float32 = 1 - 0.5522847498
		seg := [8]float32{1, 0, kk, 0, 0, kk, 0, 1}
		k.umax = 1
		k.vmax = 1
		for i := 0; i <= cornerCurveSegs && n < cornerCurveMax; i++ {
			t := float32(i) / float32(cornerCurveSegs)
			cu[n], cv[n] = shapeCubicAt(t, &seg)
			n++
		}
	}
	// The outline runs from (umax, 0) towards (0, vmax): store it sorted by
	// increasing u so the boundary v can be looked up for any u.
	k.count = n
	for i := 0; i < n; i++ {
		k.pu[i] = cu[n-1-i]
		k.pv[i] = cv[n-1-i]
	}

	us := [4]float32{0, k.umax, 0, k.umax}
	vs := [4]float32{0, 0, k.vmax, k.vmax}
	var bx, by [4]float32
	for i := 0; i < 4; i++ {
		bx[i] = k.ox + k.inx*us[i]*k.a + k.outx*vs[i]*k.b
		by[i] = k.oy + k.iny*us[i]*k.a + k.outy*vs[i]*k.b
	}
	minx, maxx, miny, maxy := bx[0], bx[0], by[0], by[0]
	for i := 1; i < 4; i++ {
		if bx[i] < minx {
			minx = bx[i]
		}
		if bx[i] > maxx {
			maxx = bx[i]
		}
		if by[i] < miny {
			miny = by[i]
		}
		if by[i] > maxy {
			maxy = by[i]
		}
	}
	k.x0 = shapeFloor(minx)
	k.y0 = shapeFloor(miny)
	k.x1 = shapeCeil(maxx) - 1
	k.y1 = shapeCeil(maxy) - 1
}

// shapeCornerVAt returns the boundary v of the corner outline at tu.
func shapeCornerVAt(k *shapeCorner, tu float32) float32 {
	hi := k.count - 1
	if tu <= k.pu[0] {
		return k.pv[0]
	}
	if tu >= k.pu[hi] {
		return k.pv[hi]
	}
	lo := 0
	for hi-lo > 1 {
		mid := (lo + hi) >> 1
		if k.pu[mid] <= tu {
			lo = mid
		} else {
			hi = mid
		}
	}
	du := k.pu[hi] - k.pu[lo]
	f := float32(0)
	if du > 0 {
		f = (tu - k.pu[lo]) / du
	}
	return k.pv[lo] + (k.pv[hi]-k.pv[lo])*f
}

type shapeGeometry struct {
	x0, y0, x1, y1 float32
	corner         [4]shapeCorner
}

// contains reports whether (px, py) is inside the rounded rectangle.
func (g *shapeGeometry) contains(px, py float32) bool {
	if px < g.x0 || py < g.y0 || px > g.x1 || py > g.y1 {
		return false
	}
	for i := 0; i < 4; i++ {
		k := &g.corner[i]
		if k.count <= 0 {
			continue
		}
		dx := px - k.ox
		dy := py - k.oy
		tu := (dx*k.inx + dy*k.iny) / k.a
		tv := (dx*k.outx + dy*k.outy) / k.b
		if tu >= k.umax || tv >= k.vmax {
			continue
		}
		if tv < shapeCornerVAt(k, tu) {
			return false
		}
	}
	return true
}

// corner flags, same bit order as RoundedCornerFlags in the gui
const (
	cornerTopLeft = 1 << iota
	cornerTopRight
	cornerBottomRight
	cornerBottomLeft
)

func shapeInitGeometry(w, h int, rx, ry float32, flags int, smooth bool) shapeGeometry {
	var g shapeGeometry
	g.x0, g.y0 = 0, 0
	g.x1, g.y1 = float32(w), float32(h)
	for i := 0; i < 4; i++ {
		g.corner[i].count = 0
		g.corner[i].x1 = -1
	}
	on := [4]bool{
		flags&cornerTopLeft != 0,
		flags&cornerTopRight != 0,
		flags&cornerBottomRight != 0,
		flags&cornerBottomLeft != 0,
	}
	var crx, cry [4]float32
	for i := 0; i < 4; i++ {
		if on[i] {
			crx[i], cry[i] = rx, ry
		}
	}
	e0 := shapeEdgeCoefficients(float32(w), crx[0], crx[1])
	e1 := shapeEdgeCoefficients(float32(h), cry[1], cry[2])
	e2 := shapeEdgeCoefficients(float32(w), crx[2], crx[3])
	e3 := shapeEdgeCoefficients(float32(h), cry[3], cry[0])

	shapeInitCorner(&g.corner[0], on[0], 0, 0, 0, 1, 1, 0, crx[0], cry[0], e3, e0, smooth)
	shapeInitCorner(&g.corner[1], on[1], float32(w), 0, -1, 0, 0, 1, crx[1], cry[1], e0, e1, smooth)
	shapeInitCorner(&g.corner[2], on[2], float32(w), float32(h), 0, -1, -1, 0, crx[2], cry[2], e1, e2, smooth)
	shapeInitCorner(&g.corner[3], on[3], 0, float32(h), 1, 0, 0, -1, crx[3], cry[3], e2, e3, smooth)

	for i := 0; i < 4; i++ {
		k := &g.corner[i]
		if k.x0 < 0 {
			k.x0 = 0
		}
		if k.y0 < 0 {
			k.y0 = 0
		}
		if k.x1 > w-1 {
			k.x1 = w - 1
		}
		if k.y1 > h-1 {
			k.y1 = h - 1
		}
	}
	return g
}

// <<< corner geometry

// roundCorners clears the pixels outside a rounded rectangle of radius r.
// top rounds the two upper corners, bottom the two lower ones. smooth != 0
// uses the continuous curvature (squircle) outline; 0 uses plain circular
// corners. Both are antialiased with the same 4x4 coverage sampling as the
// shape renderer.
func roundCorners(img *image.RGBA, r int, top, bottom bool, smooth int) {
	if r <= 0 {
		return
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if minSide := w / 2; 2*r > w {
		r = minSide
	}
	if minSide := h / 2; 2*r > h {
		r = minSide
	}
	if r <= 0 {
		return
	}
	flags := 0
	if top {
		flags |= cornerTopLeft | cornerTopRight
	}
	if bottom {
		flags |= cornerBottomLeft | cornerBottomRight
	}
	if flags == 0 {
		return
	}
	g := shapeInitGeometry(w, h, float32(r), float32(r), flags, smooth != 0)
	const step = float32(1.0 / cornerAA)
	for c := 0; c < 4; c++ {
		k := &g.corner[c]
		if k.count <= 0 || k.x1 < k.x0 || k.y1 < k.y0 {
			continue
		}
		for y := k.y0; y <= k.y1; y++ {
			for x := k.x0; x <= k.x1; x++ {
				hits := 0
				for sy := 0; sy < cornerAA; sy++ {
					fy := float32(y) + (float32(sy)+0.5)*step
					for sx := 0; sx < cornerAA; sx++ {
						fx := float32(x) + (float32(sx)+0.5)*step
						if g.contains(fx, fy) {
							hits++
						}
					}
				}
				if hits == 0 {
					img.SetRGBA(x, y, color.RGBA{})
					continue
				}
				if hits == cornerAA2 {
					continue
				}
				px := img.RGBAAt(x, y)
				a := (uint32(px.A)*uint32(hits) + uint32(cornerAA2/2)) / uint32(cornerAA2)
				img.SetRGBA(x, y, color.RGBA{R: px.R, G: px.G, B: px.B, A: uint8(a)})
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
