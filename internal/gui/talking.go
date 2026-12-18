package gui

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg" // bear images
	rand "math/rand/v2"
	"sync"
	"time"

	"charm.land/log/v2"
	fyne "fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
)

// Talking bears move their mouths. All the talk images share the open grin
// of one face template, so a "closed" frame is the same region taken from
// the Happy bear's smile. It's shown as a small patch over the grin,
// flicked on and off in a speech rhythm.
//
// The speech bubble overlaps the left part of the mouth on several images,
// so the patch is transparent left of the bubble's right edge, which is
// found from the bubble's long black border.

// The mouth region in the 1280x720 template.
var mouthRegion = image.Rect(560, 515, 790, 632)

const (
	templateW, templateH = 1280, 720
	closedMouthBear      = "Happy"
)

var (
	decodedMu    sync.Mutex
	decodedBears = map[string]image.Image{}
)

// decodeBear decodes and caches a bear's image. Safe from any goroutine.
func decodeBear(b *Bear) (image.Image, error) {
	decodedMu.Lock()
	defer decodedMu.Unlock()
	if img, ok := decodedBears[b.File]; ok {
		return img, nil
	}
	data, err := b.FileData()
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	decodedBears[b.File] = img
	return img, nil
}

// isBubbleInk reports whether a pixel looks like the bubble's border or
// drop shadow: black to mid gray, with no color.
func isBubbleInk(img image.Image, x, y int, maxLum uint32) bool {
	r, g, b, _ := img.At(x, y).RGBA()
	r, g, b = r>>8, g>>8, b>>8
	hi, lo := max(r, g, b), min(r, g, b)
	return hi < maxLum && hi-lo < 25
}

// bubbleBounds finds the speech bubble near the mouth: its right border's
// x and the rows it spans, or ok=false if there's none. The bubble is drawn
// with a thick black border that starts near the left edge of the image, so
// its top and bottom borders are long horizontal runs of near-black.
func bubbleBounds(img image.Image) (right, top, bottom int, ok bool) {
	b := img.Bounds()
	if b.Dx() != templateW || b.Dy() != templateH {
		return 0, 0, 0, false
	}
	right, top, bottom = -1, templateH, -1
	for y := 430; y < templateH; y++ {
		run, start := 0, 0
		for x := 0; x <= templateW; x++ {
			if x < templateW && isBubbleInk(img, x, y, 70) {
				if run == 0 {
					start = x
				}
				run++
				continue
			}
			if run >= 150 && start < 140 {
				right = max(right, start+run-1)
				top, bottom = min(top, y), max(bottom, y)
			}
			run = 0
		}
	}
	return right, top, bottom, right >= 0
}

// bubbleCutX returns the x just past the bubble's right side (its border
// plus drop shadow). The border is a column that's black for nearly the
// whole height of the bubble, unlike the mouth's dark inside, which can
// touch the border but is much shorter.
func bubbleCutX(img image.Image, right, top, bottom int) int {
	rows := bottom - top + 1
	columnIs := func(x int, maxLum uint32, pct int) bool {
		n := 0
		for y := top; y <= bottom; y++ {
			if isBubbleInk(img, x, y, maxLum) {
				n++
			}
		}
		return n*100 >= rows*pct
	}
	border := -1
	for x := right - 60; x <= right+60; x++ {
		if columnIs(x, 70, 60) {
			border = x
		}
	}
	if border < 0 {
		border = right
	}
	for x := border + 1; x <= border+16 && columnIs(x, 170, 60); x++ {
		border = x // drop shadow
	}
	return border + 1
}

// closedMouthPatch builds the closed-mouth patch for a talking bear: the
// closed image's mouth region, transparent wherever the talk image's
// bubble (with its border, drop shadow and pointer) is.
func closedMouthPatch(talk, closed image.Image) *image.NRGBA {
	patch := image.NewNRGBA(image.Rect(0, 0, mouthRegion.Dx(), mouthRegion.Dy()))
	draw.Draw(patch, patch.Bounds(), closed, mouthRegion.Min, draw.Src)

	right, top, bottom, ok := bubbleBounds(talk)
	if !ok {
		return patch
	}
	cut := bubbleCutX(talk, right, top, bottom)
	const shadow = 14 // the drop shadow below the bottom border
	for y := max(mouthRegion.Min.Y, top); y < min(mouthRegion.Max.Y, bottom+shadow); y++ {
		x := cut
		// Near the bottom, the pointer can stick out past the side.
		if y > bottom-30 {
			for x < cut+40 && isBubbleInk(talk, x, y, 170) {
				x++
			}
		}
		for px := mouthRegion.Min.X; px < x; px++ {
			patch.SetNRGBA(px-mouthRegion.Min.X, y-mouthRegion.Min.Y, color.NRGBA{})
		}
	}
	return patch
}

var mouthPatches = map[string]image.Image{} // by bear file; guarded by decodedMu

// loadMouthPatch returns the closed-mouth patch for a talking bear, or nil
// if it isn't one or the patch can't be made. It decodes images the first
// time, so call it off the main thread.
func loadMouthPatch(b *Bear) image.Image {
	if b == nil || b.SubCategory != "talk" {
		return nil
	}
	decodedMu.Lock()
	patch, ok := mouthPatches[b.File]
	decodedMu.Unlock()
	if ok {
		return patch
	}
	patch = makeMouthPatch(b)
	decodedMu.Lock()
	mouthPatches[b.File] = patch
	decodedMu.Unlock()
	return patch
}

func makeMouthPatch(b *Bear) image.Image {
	talk, err := decodeBear(b)
	if err != nil {
		log.Error("Talking bear: can't load", "bear", b.Name, "err", err)
		return nil
	}
	closedBear := bears.GetBear(closedMouthBear)
	if closedBear == nil {
		return nil
	}
	closed, err := decodeBear(closedBear)
	if err != nil {
		log.Error("Talking bear: can't load", "bear", closedBear.Name, "err", err)
		return nil
	}
	if talk.Bounds() != closed.Bounds() {
		return nil
	}
	return closedMouthPatch(talk, closed)
}

// talkingView is a talking bear: its image with the closed-mouth patch on
// top (hidden while the mouth is open).
type talkingView struct {
	view  *fyne.Container
	patch *canvas.Image
}

func newTalkingView(face *canvas.Image, patch image.Image) *talkingView {
	p := canvas.NewImageFromImage(patch)
	p.FillMode = canvas.ImageFillStretch
	p.Hide()
	return &talkingView{
		view:  container.New(&mouthLayout{}, face, p),
		patch: p,
	}
}

// mouthLayout stretches the face over the whole area and puts the patch
// over the mouth region, scaled the same way.
type mouthLayout struct{}

func (mouthLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	sx, sy := size.Width/templateW, size.Height/templateH
	objects[0].Move(fyne.NewPos(0, 0))
	objects[0].Resize(size)
	objects[1].Move(fyne.NewPos(float32(mouthRegion.Min.X)*sx, float32(mouthRegion.Min.Y)*sy))
	objects[1].Resize(fyne.NewSize(float32(mouthRegion.Dx())*sx, float32(mouthRegion.Dy())*sy))
}

func (mouthLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return objects[0].MinSize()
}

// mouthAnimator opens and closes a talking bear's mouth. Its methods run on
// the Fyne main thread; timers hop back to it with fyne.Do.
type mouthAnimator struct {
	gen   int // bumped to cancel the running chain
	after func(d time.Duration, fn func())
	rng   *rand.Rand
}

func newMouthAnimator() *mouthAnimator {
	return &mouthAnimator{
		after: func(d time.Duration, fn func()) {
			time.AfterFunc(d, func() { fyne.Do(fn) })
		},
		rng: rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())),
	}
}

// Start makes tv talk until Stop (or another Start).
func (m *mouthAnimator) Start(tv *talkingView) {
	m.gen++
	gen := m.gen
	next := m.speech()
	var step func()
	step = func() {
		if gen != m.gen {
			return
		}
		open, d := next()
		if open {
			tv.patch.Hide()
		} else {
			tv.patch.Show()
		}
		m.after(d, step)
	}
	step()
}

// Stop ends the current talking, if any. The view keeps whatever frame it
// was on, which doesn't matter because it's being swapped out.
func (m *mouthAnimator) Stop() { m.gen++ }

// speech returns a generator of mouth states: words of one to three
// syllables, short gaps between words, and the odd longer pause.
func (m *mouthAnimator) speech() func() (open bool, d time.Duration) {
	ms := func(lo, hi int) time.Duration { return time.Duration(lo+m.rng.IntN(hi-lo+1)) * time.Millisecond }
	syllables, open := 0, false
	return func() (bool, time.Duration) {
		if open {
			open = false
			syllables--
			if syllables > 0 {
				return false, ms(60, 110) // between syllables
			}
			if m.rng.IntN(6) == 0 {
				return false, ms(450, 800) // taking a breath
			}
			return false, ms(160, 320) // between words
		}
		if syllables <= 0 {
			syllables = 1 + m.rng.IntN(3)
		}
		open = true
		return true, ms(110, 180)
	}
}
