package gui

import (
	"testing"
	"time"

	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
)

func TestMouthPatchesForEveryTalkingBear(t *testing.T) {
	n := 0
	for i := range bears {
		b := &bears[i]
		if b.SubCategory != "talk" {
			if loadMouthPatch(b) != nil {
				t.Fatalf("%s isn't talking but got a mouth patch", b.Name)
			}
			continue
		}
		n++
		patch := loadMouthPatch(b)
		if patch == nil {
			t.Fatalf("%s: no mouth patch", b.Name)
		}
		if patch.Bounds().Dx() != mouthRegion.Dx() || patch.Bounds().Dy() != mouthRegion.Dy() {
			t.Fatalf("%s: patch %v, want the mouth region's size", b.Name, patch.Bounds())
		}
		// The right side of the mouth is never under a bubble: it's covered.
		if _, _, _, a := patch.At(mouthRegion.Dx()-20, 40).RGBA(); a != 0xffff {
			t.Fatalf("%s: right side of the patch isn't opaque", b.Name)
		}
		// Every talking image's bubble overlaps the mouth's left side, and
		// the patch leaves it alone there.
		talk, _ := decodeBear(b)
		_, top, bottom, ok := bubbleBounds(talk)
		if !ok {
			t.Fatalf("%s: no bubble found", b.Name)
		}
		y := max(top, mouthRegion.Min.Y) + 4
		if y < min(bottom, mouthRegion.Max.Y) {
			if _, _, _, a := patch.At(2, y-mouthRegion.Min.Y).RGBA(); a != 0 {
				t.Fatalf("%s: the patch covers the bubble at row %d", b.Name, y)
			}
		}
	}
	if n == 0 {
		t.Fatal("no talking bears")
	}
}

func TestBubbleBoundsOnAFaceWithoutOne(t *testing.T) {
	face, _ := decodeBear(bears.GetBear("Happy"))
	if _, _, _, ok := bubbleBounds(face); ok {
		t.Fatal("found a bubble on the Happy bear")
	}
}

func TestMouthAnimatorTalksAndStops(t *testing.T) {
	test.NewTempApp(t)
	var queued []func()
	m := newMouthAnimator()
	m.after = func(_ time.Duration, fn func()) { queued = append(queued, fn) }

	tv := newFaceView(canvas.NewImageFromImage(nil), loadMouthPatch(bears.GetBear("Talking - SSH")), nil)
	m.Start(tv)

	opens, closes := 0, 0
	for i := 0; i < 200; i++ {
		if tv.mouth.Visible() {
			closes++
		} else {
			opens++
		}
		next := queued[len(queued)-1]
		next()
	}
	if opens < 50 || closes < 50 {
		t.Fatalf("mouth open %d times, closed %d, want plenty of both", opens, closes)
	}

	m.Stop()
	before := len(queued)
	queued[len(queued)-1]() // the pending step runs after Stop...
	if len(queued) != before {
		t.Fatal("...and must not schedule another")
	}
}
