package gui

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	fyne "fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
)

func TestWhichBearsBlink(t *testing.T) {
	// Not Sad: its brows dip down into the patches.
	want := map[string]bool{"Happy": true}
	for _, b := range bears {
		if b.SubCategory == "talk" {
			want[b.Name] = true
		}
	}
	for i := range bears {
		b := &bears[i]
		if got := loadEyes(b) != nil; got != want[b.Name] {
			t.Errorf("%s: blinks=%v, want %v", b.Name, got, want[b.Name])
		}
	}
}

func TestEyePatchesCoverOnlyTheEyes(t *testing.T) {
	p := loadEyes(bears.GetBear("Happy"))
	if p == nil {
		t.Fatal("no eye patches")
	}
	for k := eyesClosed; k < eyeKinds; k++ {
		img := p.img[k]
		if img.Bounds().Dx() != eyeRegion.Dx() || img.Bounds().Dy() != eyeRegion.Dy() {
			t.Fatalf("patch %d is %v", k, img.Bounds())
		}
		covered := 0
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] > 0 {
				covered++
			}
		}
		// Two eyes, not the whole region.
		share := float64(covered) / float64(eyeRegion.Dx()*eyeRegion.Dy())
		if share < 0.15 || share > 0.6 {
			t.Fatalf("patch %d covers %.0f%% of the region", k, share*100)
		}
		// The middle, between the eyes, is left alone.
		if a := img.NRGBAAt(eyeRegion.Dx()/2, eyeRegion.Dy()/3).A; a != 0 {
			t.Fatalf("patch %d covers the bridge of the nose", k)
		}
	}
}

// fakeClock runs scheduled functions in time order.
type fakeClock struct {
	now   time.Duration
	queue []timer
}

type timer struct {
	at time.Duration
	fn func()
}

func (c *fakeClock) after(d time.Duration, fn func()) {
	c.queue = append(c.queue, timer{c.now + d, fn})
}

// advance runs everything due in the next d.
func (c *fakeClock) advance(d time.Duration) {
	end := c.now + d
	for {
		sort.SliceStable(c.queue, func(i, j int) bool { return c.queue[i].at < c.queue[j].at })
		if len(c.queue) == 0 || c.queue[0].at > end {
			c.now = end
			return
		}
		next := c.queue[0]
		c.queue = c.queue[1:]
		c.now = next.at
		next.fn()
	}
}

func newTestEyes(t *testing.T) (*eyeAnimator, *faceView, *fakeClock) {
	test.NewTempApp(t)
	clock := &fakeClock{}
	e := newEyeAnimator()
	e.after = clock.after
	f := newFaceView(canvas.NewImageFromImage(nil), nil, loadEyes(bears.GetBear("Happy")))
	return e, f, clock
}

func TestEyesBlink(t *testing.T) {
	e, f, clock := newTestEyes(t)
	e.Start(f)
	if f.eyes[eyesClosed].Visible() {
		t.Fatal("eyes start closed")
	}
	shut, open, was := 0, time.Duration(0), false
	for i := 0; i < 60000; i++ { // a minute in 1ms steps
		clock.advance(time.Millisecond)
		closed := f.eyes[eyesClosed].Visible()
		if closed && !was {
			shut++
		}
		if !closed {
			open += time.Millisecond
		}
		was = closed
	}
	if shut < 60/7 || shut > 60/2*2 {
		t.Fatalf("%d blinks in a minute", shut)
	}
	if open < 55*time.Second {
		t.Fatalf("eyes open only %v of the minute", open)
	}
}

func TestEyesGlanceAndLookBack(t *testing.T) {
	e, f, clock := newTestEyes(t)
	e.Start(f)
	e.Glance()
	if !f.eyes[eyesLeft].Visible() {
		t.Fatal("not looking at the notification")
	}
	clock.advance(glanceHold / 2)
	e.Glance() // another card: keep looking
	clock.advance(glanceHold * 3 / 4)
	if !f.eyes[eyesLeft].Visible() && !f.eyes[eyesClosed].Visible() {
		t.Fatal("looked back too soon after the second card")
	}
	clock.advance(glanceHold)
	if f.eyes[eyesLeft].Visible() {
		t.Fatal("still looking at the notifications")
	}
}

func TestEyesStopAndFacesWithoutEyes(t *testing.T) {
	e, f, clock := newTestEyes(t)
	e.Start(f)
	e.Stop()
	clock.advance(time.Minute)
	if f.eyes[eyesClosed].Visible() {
		t.Fatal("blinked after Stop")
	}
	// A bear that can't blink: nothing happens, nothing breaks.
	plain := newFaceView(canvas.NewImageFromImage(nil), nil, nil)
	e.Start(plain)
	e.Glance()
	clock.advance(time.Minute)
	if len(clock.queue) != 0 {
		t.Fatalf("%d timers pending for a face without eyes", len(clock.queue))
	}
}

// TestWriteEyeFrames renders each blinking bear open, closed and glancing,
// for eyeballing the patches:
//
//	EYE_FRAMES=/some/dir go test ./internal/gui -run TestWriteEyeFrames
func TestWriteEyeFrames(t *testing.T) {
	dir := os.Getenv("EYE_FRAMES")
	if dir == "" {
		t.Skip("set EYE_FRAMES to a directory to write frames")
	}
	test.NewTempApp(t)
	for i := range bears {
		b := &bears[i]
		eyes := loadEyes(b)
		if eyes == nil {
			continue
		}
		f := newFaceView(showBear(b), loadMouthPatch(b), eyes)
		win := test.NewWindow(f.view)
		win.SetPadded(false)
		win.Resize(fyne.NewSize(800, 450))
		for k := eyesOpen; k < eyeKinds; k++ {
			for j, p := range f.eyes {
				if p != nil {
					setVisible(p, eyeKind(j) == k)
				}
			}
			out, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s_%d.png", b.File, k)))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(out, win.Canvas().Capture()); err != nil {
				t.Fatal(err)
			}
			out.Close()
		}
		win.Close()
	}
}
