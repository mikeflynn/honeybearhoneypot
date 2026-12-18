package gui

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/vector"
)

// Art for the full-body bear in the victory celebration, generated from the
// face images so it's the same bear in the same colors.
//
// Everything is measured in template units: pixels of the 1280x720 face
// template, with the origin at the head's anchor (the middle of the face,
// template point 640,380). The head is the face image cut into a head shape
// with ears added; the bodies are drawn below and behind it.

const (
	headAnchorX, headAnchorY = 640, 380
	headRX, headRY           = 800, 640 // big enough to cover the screen at full size
	earOffsetX, earY, earR   = 514, -540, 230
	innerEarR                = 125
	artLine                  = 22 // outline width
	faceFeather              = 70 // blend from the face image into plain fur
	faceInset                = 6  // the face images' outermost pixels are lighter; blend from inside them
)

// Bounds of each piece of art, relative to the anchor.
var (
	headArt  = rect{-830, -800, 1660, 1470}
	standArt = rect{-1090, -60, 2180, 1900}
	flyArt   = rect{-2620, 100, 2920, 1390}
)

// Where the rainbow leaves the flying bear, relative to the anchor.
const (
	rainbowX     = -2370
	rainbowTop   = 330
	rainbowBand  = 123.3 // 6 bands
	standFeetY   = 1822  // bottom of the standing bear's feet
	standTopY    = -800  // top of its ears
	flyCenterY   = 335   // vertical middle of the flying bear
	flyRightX    = 830   // right edge (the head)
	flyLeftX     = -2620 // left edge (the tail)
	standFrames  = 4     // feet down, left foot up, right foot up, cheering
	standCheer   = 3
	flyingFrames = 2
)

type bearPalette struct {
	fur, line, muzzle, cheek color.RGBA
}

// samplePalette reads the bear's colors off a face image (any of the
// standard faces will do: they share a template).
func samplePalette(img image.Image) bearPalette {
	avg := func(r image.Rectangle) color.RGBA {
		var sr, sg, sb, n uint32
		for y := r.Min.Y; y < r.Max.Y; y += 2 {
			for x := r.Min.X; x < r.Max.X; x += 2 {
				cr, cg, cb, _ := img.At(x, y).RGBA()
				sr, sg, sb, n = sr+cr>>8, sg+cg>>8, sb+cb>>8, n+1
			}
		}
		if n == 0 {
			return color.RGBA{A: 0xff}
		}
		return color.RGBA{uint8(sr / n), uint8(sg / n), uint8(sb / n), 0xff}
	}
	fur := avg(image.Rect(40, 300, 140, 420))
	fur2 := avg(image.Rect(1140, 300, 1240, 420))
	fur = mix(fur, fur2, 0.5)
	nose := avg(image.Rect(610, 380, 690, 420))
	return bearPalette{
		fur:    fur,
		line:   mix(fur, nose, 0.6),
		muzzle: avg(image.Rect(600, 590, 720, 640)),
		cheek:  avg(image.Rect(270, 420, 330, 470)),
	}
}

func mix(a, b color.RGBA, p float64) color.RGBA {
	l := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*p) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 0xff}
}

// sketch draws anti-aliased shapes in template units onto an image.
type sketch struct {
	img    *image.RGBA
	q      float64 // pixels per unit
	ox, oy float64 // units at the image's top-left
}

func newSketch(r rect, q float64) *sketch {
	w := int(math.Ceil(float64(r.W) * q))
	h := int(math.Ceil(float64(r.H) * q))
	return &sketch{img: image.NewRGBA(image.Rect(0, 0, max(w, 1), max(h, 1))), q: q, ox: float64(r.X), oy: float64(r.Y)}
}

func (s *sketch) pt(x, y float64) (float32, float32) {
	return float32((x - s.ox) * s.q), float32((y - s.oy) * s.q)
}

func (s *sketch) fill(c color.Color, path func(z *vector.Rasterizer)) {
	b := s.img.Bounds()
	z := vector.NewRasterizer(b.Dx(), b.Dy())
	z.DrawOp = draw.Over
	path(z)
	z.Draw(s.img, b, image.NewUniform(c), image.Point{})
}

const kappa = 0.5523 // cubic Bézier approximation of a quarter circle

func (s *sketch) ellipse(cx, cy, rx, ry float64, c color.Color) {
	s.fill(c, func(z *vector.Rasterizer) {
		m := func(x, y float64) (float32, float32) { return s.pt(cx+x, cy+y) }
		z.MoveTo(m(rx, 0))
		cube := func(x1, y1, x2, y2, x3, y3 float64) {
			a, b := m(x1, y1)
			c2, d := m(x2, y2)
			e, f := m(x3, y3)
			z.CubeTo(a, b, c2, d, e, f)
		}
		cube(rx, ry*kappa, rx*kappa, ry, 0, ry)
		cube(-rx*kappa, ry, -rx, ry*kappa, -rx, 0)
		cube(-rx, -ry*kappa, -rx*kappa, -ry, 0, -ry)
		cube(rx*kappa, -ry, rx, -ry*kappa, rx, 0)
		z.ClosePath()
	})
}

func (s *sketch) roundRect(x0, y0, x1, y1, r float64, c color.Color) {
	r = math.Min(r, math.Min((x1-x0)/2, (y1-y0)/2))
	s.fill(c, func(z *vector.Rasterizer) {
		k := r * (1 - kappa)
		cube := func(ax, ay, bx, by, ex, ey float64) {
			a, b := s.pt(ax, ay)
			c2, d := s.pt(bx, by)
			e, f := s.pt(ex, ey)
			z.CubeTo(a, b, c2, d, e, f)
		}
		z.MoveTo(s.pt(x0+r, y0))
		z.LineTo(s.pt(x1-r, y0))
		cube(x1-k, y0, x1, y0+k, x1, y0+r)
		z.LineTo(s.pt(x1, y1-r))
		cube(x1, y1-k, x1-k, y1, x1-r, y1)
		z.LineTo(s.pt(x0+r, y1))
		cube(x0+k, y1, x0, y1-k, x0, y1-r)
		z.LineTo(s.pt(x0, y0+r))
		cube(x0, y0+k, x0+k, y0, x0+r, y0)
		z.ClosePath()
	})
}

// Outlined shapes: the outline is the same shape grown by artLine.
func (s *sketch) outlinedEllipse(cx, cy, rx, ry float64, p bearPalette) {
	s.ellipse(cx, cy, rx+artLine, ry+artLine, p.line)
	s.ellipse(cx, cy, rx, ry, p.fur)
}

func (s *sketch) outlinedRoundRect(x0, y0, x1, y1, r float64, p bearPalette) {
	s.roundRect(x0-artLine, y0-artLine, x1+artLine, y1+artLine, r+artLine, p.line)
	s.roundRect(x0, y0, x1, y1, r, p.fur)
}

// buildHead cuts a face image into a bear head with ears, at q pixels per
// unit. The face keeps its exact pixels (so at full size the head matches
// the face on screen); outside it, it blends into plain fur.
func buildHead(face image.Image, p bearPalette, q float64) *image.RGBA {
	s := newSketch(headArt, q)
	for _, side := range []float64{-1, 1} {
		s.ellipse(side*earOffsetX, earY, earR+artLine, earR+artLine, p.line)
	}
	s.ellipse(0, 0, headRX+artLine, headRY+artLine, p.line)
	for _, side := range []float64{-1, 1} {
		s.ellipse(side*earOffsetX, earY, earR, earR, p.fur)
	}
	s.ellipse(0, 0, headRX, headRY, p.fur)

	// The face, scaled to q, then feathered into the fur around it.
	fb := face.Bounds()
	fw, fh := int(math.Round(templateW*q)), int(math.Round(templateH*q))
	scaled := image.NewRGBA(image.Rect(0, 0, fw, fh))
	xdraw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), face, fb, xdraw.Src, nil)
	offX := int(math.Round((-headAnchorX - s.ox) * q))
	offY := int(math.Round((-headAnchorY - s.oy) * q))
	draw.Draw(s.img, scaled.Bounds().Add(image.Pt(offX, offY)), scaled, image.Point{}, draw.Src)

	feather := int(faceFeather * q)
	in := int(math.Ceil(faceInset * q))
	b := s.img.Bounds()
	for y := max(0, offY-feather); y < min(b.Dy(), offY+fh+feather); y++ {
		for x := max(0, offX-feather); x < min(b.Dx(), offX+fw+feather); x++ {
			fx, fy := x-offX, y-offY
			if fx >= in && fx < fw-in && fy >= in && fy < fh-in {
				continue // inside the face
			}
			// Only inside the head.
			ux := (float64(x)/q + s.ox) / headRX
			uy := (float64(y)/q + s.oy) / headRY
			if ux*ux+uy*uy > 1 {
				continue
			}
			cx, cy := min(max(fx, in), fw-1-in), min(max(fy, in), fh-1-in)
			d := math.Hypot(float64(fx-cx), float64(fy-cy))
			a := 1 - d/float64(feather)
			if a <= 0 {
				continue
			}
			edge := scaled.RGBAAt(cx, cy)
			cur := s.img.RGBAAt(x, y)
			if fx >= 0 && fx < fw && fy >= 0 && fy < fh {
				cur = p.fur // the inset edge: blend over fur, not the light edge pixels
			}
			s.img.SetRGBA(x, y, mix(cur, edge, a))
		}
	}

	for _, side := range []float64{-1, 1} {
		s.ellipse(side*(earOffsetX-30), earY+40, innerEarR, innerEarR, p.muzzle)
	}
	return s.img
}

// buildStanding draws the standing body (it goes under the head). frame is
// 0 for both feet down, 1 or 2 for the left or right foot lifted mid-step,
// and standCheer for arms up.
func buildStanding(p bearPalette, frame int, q float64) *image.RGBA {
	s := newSketch(standArt, q)
	for i, side := range []float64{-1, 1} {
		fy := 1650.0
		if frame == i+1 {
			fy -= 110
		}
		s.outlinedEllipse(side*330, fy, 250, 150, p)
		s.ellipse(side*330, fy+45, 150, 70, p.muzzle)
	}
	s.outlinedEllipse(0, 1080, 640, 600, p)
	s.ellipse(0, 1160, 400, 380, p.muzzle)
	for _, side := range []float64{-1, 1} {
		if frame == standCheer {
			// Arms up in a V, out past the sides of the head.
			s.capsule(side*500, 820, side*900, 120, 150, p.line, artLine)
			s.capsule(side*500, 820, side*900, 120, 150, p.fur, 0)
			s.ellipse(side*900, 120, 95, 95, p.muzzle)
		} else {
			s.outlinedEllipse(side*610, 980, 180, 300, p)
		}
	}
	return s.img
}

// capsule fills a rounded bar from (x0,y0) to (x1,y1), r thick on each side
// plus grow.
func (s *sketch) capsule(x0, y0, x1, y1, r float64, c color.Color, grow float64) {
	r += grow
	dx, dy := x1-x0, y1-y0
	l := math.Hypot(dx, dy)
	nx, ny := -dy/l*r, dx/l*r
	s.fill(c, func(z *vector.Rasterizer) {
		z.MoveTo(s.pt(x0+nx, y0+ny))
		z.LineTo(s.pt(x1+nx, y1+ny))
		z.LineTo(s.pt(x1-nx, y1-ny))
		z.LineTo(s.pt(x0-nx, y0-ny))
		z.ClosePath()
	})
	s.ellipse(x0, y0, r, r, c)
	s.ellipse(x1, y1, r, r, c)
}

// buildFlying draws the flying body: a long loaf stretched out behind the
// head with four paddling legs. frame 0 and 1 swing the legs.
func buildFlying(p bearPalette, frame int, q float64) *image.RGBA {
	s := newSketch(flyArt, q)
	s.outlinedEllipse(-2380, 450, 170, 150, p) // tail
	for i, x := range []float64{-2000, -1550, -650, -200} {
		swing := 90.0
		if (i+frame)%2 == 1 {
			swing = -90
		}
		s.outlinedRoundRect(x+swing-120, 1050, x+swing+120, 1450, 110, p)
		s.ellipse(x+swing, 1400, 95, 45, p.muzzle)
	}
	s.outlinedRoundRect(-2380, 140, 260, 1260, 520, p)
	s.roundRect(-2150, 880, -100, 1200, 160, p.muzzle)
	return s.img
}

// mipChain returns img and successively halved copies down to about minW
// wide, so a shrinking image can be drawn from a texture near its size.
func mipChain(img *image.RGBA, minW int) []*image.RGBA {
	levels := []*image.RGBA{img}
	for {
		last := levels[len(levels)-1]
		w, h := last.Bounds().Dx()/2, last.Bounds().Dy()/2
		if w < minW || h < 2 {
			return levels
		}
		next := image.NewRGBA(image.Rect(0, 0, w, h))
		xdraw.BiLinear.Scale(next, next.Bounds(), last, last.Bounds(), xdraw.Src, nil)
		levels = append(levels, next)
	}
}
