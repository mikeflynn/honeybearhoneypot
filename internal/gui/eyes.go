package gui

import (
	"image"
	"image/color"
	rand "math/rand/v2"
	"time"

	"charm.land/log/v2"
	fyne "fyne.io/fyne/v2"
)

// Bears with the standard open eyes (Happy and all the talking bears)
// blink every few seconds, and glance over at the notifications when one
// slides in. The closed eyes come from the Sleeping bear and the glance from
// Look Left (the feed is on the left of the screen); both share the face
// template, so each is a small patch over the eyes, transparent everywhere
// it matches the Happy bear.

// The eye region in the 1280x720 template.
var eyeRegion = image.Rect(350, 195, 950, 370)

type eyeKind int

const (
	eyesOpen eyeKind = iota // no patch: the bear's own eyes
	eyesClosed
	eyesLeft
	eyeKinds
)

const (
	openEyesBear = "Happy"
	eyeDiff      = 60   // summed RGB difference that counts as a change
	eyeMaxDiffer = 0.02 // share of eye pixels a bear may differ by and still blink
)

var eyeSources = [eyeKinds]string{eyesClosed: "Sleeping", eyesLeft: "Look Left"}

// eyePatches are the closed and glancing eyes, cut to eyeRegion.
type eyePatches struct {
	img  [eyeKinds]*image.NRGBA
	mask []image.Point // template pixels any patch covers, for checking bears
}

var (
	eyesBuilt    bool
	eyesShared   *eyePatches
	eyesEligible = map[string]bool{} // by bear file
)

// loadEyes returns the eye patches if b has the standard open eyes, or nil.
// It decodes images the first time, so call it off the main thread.
func loadEyes(b *Bear) *eyePatches {
	if b == nil {
		return nil
	}
	decodedMu.Lock()
	built, patches := eyesBuilt, eyesShared
	ok, known := eyesEligible[b.File]
	decodedMu.Unlock()
	if !built {
		patches = makeEyePatches()
		decodedMu.Lock()
		eyesBuilt, eyesShared = true, patches
		decodedMu.Unlock()
	}
	if patches == nil {
		return nil
	}
	if !known {
		ok = hasOpenEyes(b, patches)
		decodedMu.Lock()
		eyesEligible[b.File] = ok
		decodedMu.Unlock()
	}
	if !ok {
		return nil
	}
	return patches
}

func colorDiff(a, b color.Color) int {
	r1, g1, b1, _ := a.RGBA()
	r2, g2, b2, _ := b.RGBA()
	abs := func(p, q uint32) int {
		if v := int(p>>8) - int(q>>8); v >= 0 {
			return v
		} else {
			return -v
		}
	}
	return abs(r1, r2) + abs(g1, g2) + abs(b1, b2)
}

func makeEyePatches() *eyePatches {
	load := func(name string) image.Image {
		b := bears.GetBear(name)
		if b == nil {
			return nil
		}
		img, err := decodeBear(b)
		if err != nil {
			log.Error("Bear eyes: can't load", "bear", name, "err", err)
			return nil
		}
		if img.Bounds().Dx() != templateW || img.Bounds().Dy() != templateH {
			return nil
		}
		return img
	}
	base := load(openEyesBear)
	if base == nil {
		return nil
	}
	p := &eyePatches{}
	seen := map[image.Point]bool{}
	for k := eyesClosed; k < eyeKinds; k++ {
		src := load(eyeSources[k])
		if src == nil {
			return nil
		}
		// Where the source differs from the open eyes...
		changed := image.NewAlpha(image.Rect(0, 0, eyeRegion.Dx(), eyeRegion.Dy()))
		for y := eyeRegion.Min.Y; y < eyeRegion.Max.Y; y++ {
			for x := eyeRegion.Min.X; x < eyeRegion.Max.X; x++ {
				if colorDiff(base.At(x, y), src.At(x, y)) > eyeDiff {
					changed.SetAlpha(x-eyeRegion.Min.X, y-eyeRegion.Min.Y, color.Alpha{0xff})
				}
			}
		}
		// ...grown a little to take in the anti-aliased edges, then softened.
		cover := feather(dilate(changed, 5), 2)
		img := image.NewNRGBA(changed.Rect)
		for y := 0; y < eyeRegion.Dy(); y++ {
			for x := 0; x < eyeRegion.Dx(); x++ {
				a := cover.AlphaAt(x, y).A
				if a == 0 {
					continue
				}
				if pt := (image.Point{x + eyeRegion.Min.X, y + eyeRegion.Min.Y}); !seen[pt] {
					seen[pt] = true
					p.mask = append(p.mask, pt)
				}
				c := color.NRGBAModel.Convert(src.At(x+eyeRegion.Min.X, y+eyeRegion.Min.Y)).(color.NRGBA)
				c.A = a
				img.SetNRGBA(x, y, c)
			}
		}
		p.img[k] = img
	}
	return p
}

// feather box-blurs a mask by r pixels.
func feather(m *image.Alpha, r int) *image.Alpha {
	b := m.Bounds()
	out := image.NewAlpha(b)
	n := (2*r + 1) * (2*r + 1)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			sum := 0
			for dy := -r; dy <= r; dy++ {
				for dx := -r; dx <= r; dx++ {
					if (image.Point{x + dx, y + dy}).In(b) {
						sum += int(m.AlphaAt(x+dx, y+dy).A)
					}
				}
			}
			out.SetAlpha(x, y, color.Alpha{uint8(sum / n)})
		}
	}
	return out
}

// hasOpenEyes reports whether b's eyes match the Happy bear's, so the
// patches fit it.
func hasOpenEyes(b *Bear, p *eyePatches) bool {
	img, err := decodeBear(b)
	if err != nil || img.Bounds().Dx() != templateW || img.Bounds().Dy() != templateH {
		return false
	}
	base, err := decodeBear(bears.GetBear(openEyesBear))
	if err != nil {
		return false
	}
	differ := 0
	for _, pt := range p.mask {
		if colorDiff(base.At(pt.X, pt.Y), img.At(pt.X, pt.Y)) > eyeDiff {
			differ++
		}
	}
	return float64(differ) <= eyeMaxDiffer*float64(len(p.mask))
}

// eyeAnimator blinks the bear on screen and makes it glance at new
// notifications. Its methods run on the Fyne main thread; timers hop back
// to it with fyne.Do. It only ever schedules one blink at a time, so it
// costs nothing between blinks.
type eyeAnimator struct {
	gen      int // bumped to cancel everything for the current face
	glances  int // bumped by each glance, so only the last one looks back
	face     *faceView
	look     eyeKind // where the eyes are pointing (open or left)
	blinking bool
	after    func(d time.Duration, fn func())
	rng      *rand.Rand
}

func newEyeAnimator() *eyeAnimator {
	return &eyeAnimator{
		after: func(d time.Duration, fn func()) {
			time.AfterFunc(d, func() { fyne.Do(fn) })
		},
		rng: rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())),
	}
}

const (
	blinkMin    = 2500 * time.Millisecond
	blinkMax    = 6500 * time.Millisecond
	blinkShut   = 130 * time.Millisecond
	glanceHold  = 1600 * time.Millisecond
	doubleBlink = 5 // one blink in this many is a double
)

func (e *eyeAnimator) ms(lo, hi time.Duration) time.Duration {
	return lo + time.Duration(e.rng.Int64N(int64(hi-lo)+1))
}

// Start animates f's eyes (if it has the patches) until Stop or another
// Start.
func (e *eyeAnimator) Start(f *faceView) {
	e.gen++
	e.face, e.look, e.blinking = f, eyesOpen, false
	if !f.hasEyes() {
		return
	}
	e.show(eyesOpen)
	e.scheduleBlink()
}

// Stop leaves the eyes as they are and cancels what's pending.
func (e *eyeAnimator) Stop() {
	e.gen++
	e.face = nil
}

// Glance looks over at the notifications for a moment. Another glance
// while looking keeps the eyes there longer.
func (e *eyeAnimator) Glance() {
	if !e.face.hasEyes() {
		return
	}
	e.glances++
	gen, glance := e.gen, e.glances
	e.look = eyesLeft
	if !e.blinking {
		e.show(eyesLeft)
	}
	e.after(glanceHold, func() {
		if gen != e.gen || glance != e.glances {
			return
		}
		// Looking back, with a blink on the way.
		e.look = eyesOpen
		if !e.blinking {
			e.blink(gen, false)
		}
	})
}

func (e *eyeAnimator) scheduleBlink() {
	gen := e.gen
	e.after(e.ms(blinkMin, blinkMax), func() {
		if gen != e.gen {
			return
		}
		e.blink(gen, e.rng.IntN(doubleBlink) == 0)
		e.scheduleBlink()
	})
}

// blink shuts the eyes briefly, then opens them wherever they're looking.
func (e *eyeAnimator) blink(gen int, again bool) {
	e.blinking = true
	e.show(eyesClosed)
	e.after(e.ms(blinkShut-20*time.Millisecond, blinkShut+20*time.Millisecond), func() {
		if gen != e.gen {
			return
		}
		e.blinking = false
		e.show(e.look)
		if again {
			e.after(e.ms(120*time.Millisecond, 180*time.Millisecond), func() {
				if gen == e.gen && !e.blinking {
					e.blink(gen, false)
				}
			})
		}
	})
}

func (e *eyeAnimator) show(k eyeKind) {
	for i, p := range e.face.eyes {
		if p != nil {
			setVisible(p, eyeKind(i) == k)
		}
	}
}
