package gui

import (
	"image"
	"image/color"
	"math"
	"math/rand"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// The victory banner is a heavy steel plate with the words stamped on it.
// It drops in from above the screen, slams down and stays put while
// everything else goes wild, then drops away before the landing.

const (
	plateWidthFrac  = 0.84 // of the screen
	plateHeightFrac = 0.19
	plateTopFrac    = 0.035
	plateShadow     = 0.07 // the drop shadow under the plate, of its height
	plateQ          = 2.0  // pixels per dp in the plate image

	tPlateDrop   = tLaunch + 0.45
	plateFall    = 0.36 // seconds from above the screen to the slam
	tPlateSlam   = tPlateDrop + plateFall
	tPlateLeave  = tFlyEnd - 0.75
	plateLeaving = 0.55 // seconds to fall off the bottom of the screen

	dustCount = 26
	dustLife  = 0.75
)

var (
	steelLight = color.RGBA{R: 0xe4, G: 0xe8, B: 0xec, A: 0xff}
	steelMid   = color.RGBA{R: 0xa8, G: 0xaf, B: 0xb8, A: 0xff}
	steelDark  = color.RGBA{R: 0x6e, G: 0x75, B: 0x7f, A: 0xff}
	steelEdge  = color.RGBA{R: 0x14, G: 0x17, B: 0x1b, A: 0xff}
	stampInk   = color.RGBA{R: 0x1a, G: 0x1d, B: 0x22, A: 0xff}
	stampLight = color.RGBA{R: 0x8d, G: 0x95, B: 0xa0, A: 0xff}
	dustColor  = color.NRGBA{R: 0xc9, G: 0xcd, B: 0xd3, A: 0xff}
)

// plateRect is where the plate (with its shadow) sits once it has landed.
func (s stage) plateRect() rect {
	w := plateWidthFrac * s.w
	h := plateHeightFrac * s.h * (1 + plateShadow)
	return rect{float32((s.w - w) / 2), float32(plateTopFrac * s.h), float32(w), float32(h)}
}

// plate reports whether the plate is on screen at t, and its top edge.
func (s stage) plate(t float64) (bool, float32) {
	r := s.plateRect()
	base, h := float64(r.Y), float64(r.H)
	switch {
	case t < tPlateDrop:
		return false, 0
	case t < tPlateSlam:
		// Falling under gravity from just above the screen.
		p := (t - tPlateDrop) / plateFall
		return true, float32(lerp(-h-0.02*s.h, base, p*p))
	case t < tPlateLeave:
		// Two small, quick bounces, then dead still.
		dt := t - tPlateSlam
		y := base
		if dt < 0.16 {
			y -= 0.03 * s.h * math.Sin(math.Pi*dt/0.16)
		} else if dt < 0.26 {
			y -= 0.008 * s.h * math.Sin(math.Pi*(dt-0.16)/0.1)
		}
		return true, float32(y)
	default:
		// Drops away off the bottom.
		p := (t - tPlateLeave) / plateLeaving
		y := base + p*p*(s.h-base+0.05*s.h)
		return y < s.h, float32(y)
	}
}

// dust puffs out from under the plate's bottom edge when it slams down.
func (s stage) dust(t float64) []particle {
	out := make([]particle, dustCount)
	age := t - tPlateSlam
	if age < 0 || age > dustLife {
		return out
	}
	r := s.plateRect()
	bottom := float64(r.Y) + float64(r.H)/(1+plateShadow)
	p := age / dustLife
	for i := range out {
		side := 1.0
		if i%2 == 0 {
			side = -1
		}
		// From near each bottom corner, out sideways and a little up.
		x0 := float64(r.X) + float64(r.W)/2 + side*float64(r.W)*(0.5-0.08*hash01(i, 31))
		speed := (0.08 + 0.14*hash01(i, 32)) * s.w
		rise := (0.01 + 0.05*hash01(i, 33)) * s.h
		x := x0 + side*speed*easeOut(p)*0.6
		y := bottom - rise*easeOut(p) + 0.02*s.h*hash01(i, 34)
		sz := (0.012 + 0.018*hash01(i, 35)) * s.h * (1 - p)
		out[i] = particle{Visible: sz > 0.5, X: float32(x - sz/2), Y: float32(y - sz/2), W: float32(sz), H: float32(sz)}
	}
	return out
}

var (
	stampFontOnce sync.Once
	stampFont     *sfnt.Font
	stampFontErr  error
)

func loadStampFont() (*sfnt.Font, error) {
	stampFontOnce.Do(func() {
		stampFont, stampFontErr = opentype.Parse(theme.DefaultTextBoldFont().Content())
	})
	return stampFont, stampFontErr
}

// buildPlate draws the steel plate, w×h dp (its shadow included), at
// plateQ pixels per dp.
func buildPlate(size fyne.Size, text string) (*image.RGBA, error) {
	r := newStage(size).plateRect()
	W := int(math.Ceil(float64(r.W) * plateQ))
	Htotal := int(math.Ceil(float64(r.H) * plateQ))
	H := int(float64(Htotal) / (1 + plateShadow))
	img := image.NewRGBA(image.Rect(0, 0, W, Htotal))

	fh := float64(H)
	radius := 0.1 * fh
	edge := math.Max(2, 0.035*fh)

	// Masks for the plate's outline and its inner face.
	shape := roundRectMask(W, Htotal, 0, 0, float64(W), fh, radius)
	shadow := roundRectMask(W, Htotal, 0.01*fh, plateShadow*fh, float64(W)-0.01*fh, fh+plateShadow*fh, radius)
	face := roundRectMask(W, Htotal, edge, edge, float64(W)-edge, fh-edge, radius-edge)

	// Brushed steel: a top-to-bottom sheen with fine horizontal streaks.
	rng := rand.New(rand.NewSource(7))
	streak := make([]float64, W+64)
	for i := range streak {
		streak[i] = rng.Float64()
	}
	rowShift := make([]int, Htotal)
	rowTone := make([]float64, Htotal)
	for y := range rowShift {
		rowShift[y] = rng.Intn(64)
		rowTone[y] = (rng.Float64() - 0.5) * 10
	}
	brushed := func(x, y int) color.RGBA {
		v := float64(y) / fh
		var c color.RGBA
		switch {
		case v < 0.45:
			c = mix(steelLight, steelMid, v/0.45)
		default:
			c = mix(steelMid, steelDark, math.Min(1, (v-0.45)/0.55))
		}
		// Smooth the streak noise along the row so it reads as brushing.
		i := x + rowShift[y]
		n := (streak[i%len(streak)] + streak[(i+1)%len(streak)] + streak[(i+2)%len(streak)]) / 3
		d := rowTone[y] + (n-0.5)*14
		return shade(c, d)
	}

	// The bevel: light along the top inner edge, dark along the bottom.
	bevel := math.Max(1.5, 0.03*fh)
	for y := 0; y < Htotal; y++ {
		for x := 0; x < W; x++ {
			var c color.RGBA
			var a float64
			if sa := alphaAt(shadow, x, y); sa > 0 {
				c, a = color.RGBA{A: 0xff}, sa*0.45
			}
			if oa := alphaAt(shape, x, y); oa > 0 {
				c, a = over(c, a, steelEdge, oa)
			}
			if fa := alphaAt(face, x, y); fa > 0 {
				col := brushed(x, y)
				up := alphaAt(face, x, y-int(bevel))
				down := alphaAt(face, x, y+int(bevel))
				switch {
				case up < 0.5:
					col = mix(col, color.RGBA{0xff, 0xff, 0xff, 0xff}, 0.65)
				case down < 0.5:
					col = mix(col, steelEdge, 0.45)
				}
				c, a = over(c, a, col, fa)
			}
			if a > 0 {
				img.SetRGBA(x, y, premul(c, a))
			}
		}
	}

	// Rivets in the corners.
	sk := &sketch{img: img, q: 1}
	rr := 0.065 * fh
	inset := 0.13 * fh
	for _, p := range [][2]float64{{inset + 0.2*fh, inset}, {float64(W) - inset - 0.2*fh, inset}, {inset + 0.2*fh, fh - inset}, {float64(W) - inset - 0.2*fh, fh - inset}} {
		sk.ellipse(p[0]+rr*0.25, p[1]+rr*0.3, rr, rr, color.RGBA{A: 0x70})
		sk.ellipse(p[0], p[1], rr, rr, steelEdge)
		sk.ellipse(p[0], p[1], rr*0.8, rr*0.8, steelDark)
		sk.ellipse(p[0]-rr*0.1, p[1]-rr*0.1, rr*0.62, rr*0.62, steelMid)
		sk.ellipse(p[0]-rr*0.3, p[1]-rr*0.3, rr*0.25, rr*0.25, color.RGBA{0xf4, 0xf6, 0xf8, 0xff})
	}

	// The words, extra heavy: the bold font thickened.
	if err := stampText(img, text, inset+0.45*fh, float64(W)-inset-0.45*fh, 0.12*fh, 0.86*fh); err != nil {
		return nil, err
	}
	return img, nil
}

// stampText draws text as thick raised letters, fitted and centered in the
// box x0..x1, y0..y1.
func stampText(img *image.RGBA, text string, x0, x1, y0, y1 float64) error {
	f, err := loadStampFont()
	if err != nil {
		return err
	}
	// Measure at a reference size, then scale to fit.
	const ref = 100.0
	track := 0.04 // extra space between letters, of the font size
	measure := func(size float64) (w float64, face font.Face, err error) {
		face, err = opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
		if err != nil {
			return 0, nil, err
		}
		for _, ch := range text {
			adv, _ := face.GlyphAdvance(ch)
			w += float64(adv)/64 + track*size
		}
		return w - track*size, face, nil
	}
	w, _, err := measure(ref)
	if err != nil {
		return err
	}
	// Cap height of the bold font is about 0.71 of its size.
	size := math.Min(ref*(x1-x0)/w, (y1-y0)/0.71*0.82)
	w, face, err := measure(size)
	if err != nil {
		return err
	}
	defer face.Close()

	b := img.Bounds()
	mask := image.NewAlpha(b)
	x := (x0+x1)/2 - w/2
	base := (y0+y1)/2 + 0.71*size/2
	d := &font.Drawer{Dst: mask, Src: image.Opaque, Face: face}
	for _, ch := range text {
		d.Dot = fixed.Point26_6{X: fixed.Int26_6(x * 64), Y: fixed.Int26_6(base * 64)}
		d.DrawString(string(ch))
		adv, _ := face.GlyphAdvance(ch)
		x += float64(adv)/64 + track*size
	}
	thick := dilate(mask, int(math.Max(1, math.Round(0.035*size))))

	// Shadow down-right, the letters, then a light edge along their tops.
	off := int(math.Max(2, math.Round(0.05*size)))
	lip := int(math.Max(1, math.Round(0.025*size)))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if sa := alphaAt(thick, x-off, y-off); sa > 0 {
				blend(img, x, y, color.RGBA{A: 0xff}, sa*0.55)
			}
		}
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			a := alphaAt(thick, x, y)
			if a == 0 {
				continue
			}
			c := stampInk
			if alphaAt(thick, x, y-lip) < 0.5 {
				c = stampLight
			}
			blend(img, x, y, c, a)
		}
	}
	return nil
}

// dilate thickens a mask by r pixels.
func dilate(m *image.Alpha, r int) *image.Alpha {
	b := m.Bounds()
	out := image.NewAlpha(b)
	var offs []image.Point
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			if dx*dx+dy*dy <= r*r {
				offs = append(offs, image.Point{dx, dy})
			}
		}
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if m.AlphaAt(x, y).A == 0 {
				continue
			}
			a := m.AlphaAt(x, y).A
			for _, o := range offs {
				p := image.Point{x + o.X, y + o.Y}
				if p.In(b) && out.AlphaAt(p.X, p.Y).A < a {
					out.SetAlpha(p.X, p.Y, color.Alpha{a})
				}
			}
		}
	}
	return out
}

func roundRectMask(w, h int, x0, y0, x1, y1, r float64) *image.Alpha {
	sk := &sketch{img: image.NewRGBA(image.Rect(0, 0, w, h)), q: 1}
	sk.roundRect(x0, y0, x1, y1, r, color.White)
	m := image.NewAlpha(sk.img.Bounds())
	for i := range m.Pix {
		m.Pix[i] = sk.img.Pix[i*4+3]
	}
	return m
}

func alphaAt(m *image.Alpha, x, y int) float64 {
	if !(image.Point{x, y}).In(m.Rect) {
		return 0
	}
	return float64(m.AlphaAt(x, y).A) / 255
}

func shade(c color.RGBA, d float64) color.RGBA {
	l := func(v uint8) uint8 { return uint8(math.Max(0, math.Min(255, float64(v)+d))) }
	return color.RGBA{l(c.R), l(c.G), l(c.B), 0xff}
}

// over composites the opaque color top at coverage ta over (c, a).
func over(c color.RGBA, a float64, top color.RGBA, ta float64) (color.RGBA, float64) {
	out := ta + a*(1-ta)
	if out == 0 {
		return c, 0
	}
	m := func(x, y uint8) uint8 {
		return uint8((float64(y)*ta + float64(x)*a*(1-ta)) / out)
	}
	return color.RGBA{m(c.R, top.R), m(c.G, top.G), m(c.B, top.B), 0xff}, out
}

func premul(c color.RGBA, a float64) color.RGBA {
	p := func(v uint8) uint8 { return uint8(float64(v) * a) }
	return color.RGBA{p(c.R), p(c.G), p(c.B), uint8(255 * a)}
}

// blend paints the opaque color c at coverage a over a premultiplied pixel.
func blend(img *image.RGBA, x, y int, c color.RGBA, a float64) {
	d := img.RGBAAt(x, y)
	k := 1 - a
	img.SetRGBA(x, y, color.RGBA{
		uint8(float64(c.R)*a + float64(d.R)*k),
		uint8(float64(c.G)*a + float64(d.G)*k),
		uint8(float64(c.B)*a + float64(d.B)*k),
		uint8(255*a + float64(d.A)*k),
	})
}
