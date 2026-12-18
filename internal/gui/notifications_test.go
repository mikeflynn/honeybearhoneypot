package gui

import (
	"fmt"
	"image/color"
	"testing"
	"time"

	fyne "fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
	"github.com/mikeflynn/honeybearhoneypot/internal/entity"
)

// newTestFeed returns a feed whose expiry timers are collected instead of
// scheduled, so tests can fire them. The test driver runs animations
// straight to their end.
func newTestFeed(t *testing.T, maxLength int) (*notificationFeed, *[]func()) {
	test.NewTempApp(t)
	f := newNotificationFeed(maxLength, time.Minute)
	var timers []func()
	f.after = func(_ time.Duration, fn func()) { timers = append(timers, fn) }
	return f, &timers
}

func ev(n int) *entity.Event {
	return &entity.Event{User: fmt.Sprintf("u%d", n), Host: "h", Type: "typed", Action: "ls"}
}

func feedUsers(f *notificationFeed) []string {
	var users []string
	for _, it := range f.items {
		users = append(users, it.event.User)
	}
	return users
}

func TestFeedAddSettlesInPlace(t *testing.T) {
	f, _ := newTestFeed(t, 5)
	f.Add(ev(1))

	if len(f.box.Objects) != 1 || len(f.items) != 1 {
		t.Fatalf("box has %d objects, %d items; want 1", len(f.box.Objects), len(f.items))
	}
	l := f.items[0].layout
	if l.hidden != 0 || l.reveal != 1 {
		t.Fatalf("after entering: hidden=%v reveal=%v, want 0 and 1", l.hidden, l.reveal)
	}

	// The highlight fades back to the resting color.
	bg := f.items[0].slot.Objects[0].(*fyne.Container).Objects[0].(*canvas.Rectangle)
	if r, g, b, a := bg.FillColor.RGBA(); color.NRGBAModel.Convert(bg.FillColor) != notifRestColor {
		t.Fatalf("card color = %v %v %v %v, want the resting color", r, g, b, a)
	}

	if got := f.box.MinSize().Height; got != notifCardHeight+notifGap {
		t.Fatalf("feed height = %v, want one card", got)
	}
}

func TestFeedNewestFirstAndCapped(t *testing.T) {
	f, _ := newTestFeed(t, 3)
	for i := 1; i <= 5; i++ {
		f.Add(ev(i))
	}
	got := feedUsers(f)
	want := []string{"u5", "u4", "u3"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("feed = %v, want %v", got, want)
	}
	if len(f.box.Objects) != 3 {
		t.Fatalf("box has %d objects, want 3", len(f.box.Objects))
	}
	for i, it := range f.items {
		if f.box.Objects[i] != it.slot {
			t.Fatalf("box order doesn't match items at %d", i)
		}
	}
}

func TestFeedExpiry(t *testing.T) {
	f, timers := newTestFeed(t, 5)
	f.Add(ev(1))
	f.Add(ev(2))
	if len(*timers) != 2 {
		t.Fatalf("scheduled %d expiries, want 2", len(*timers))
	}

	(*timers)[0]() // u1 expires
	if got := feedUsers(f); fmt.Sprint(got) != "[u2]" {
		t.Fatalf("after expiry feed = %v, want [u2]", got)
	}

	// Expiring a card that was already removed is harmless.
	(*timers)[0]()
	(*timers)[1]()
	if len(f.items) != 0 || len(f.box.Objects) != 0 {
		t.Fatalf("feed not empty: %d items, %d objects", len(f.items), len(f.box.Objects))
	}
}

func TestSlideLayout(t *testing.T) {
	card := canvas.NewRectangle(color.Black)
	l := &slideLayout{hidden: 0.5, reveal: 0.5}
	l.Layout([]fyne.CanvasObject{card}, fyne.NewSize(200, 49))

	if card.Size() != fyne.NewSize(200, notifCardHeight) {
		t.Fatalf("card size = %v, want full card height regardless of slot", card.Size())
	}
	if want := -0.5 * (200 + notifGap); card.Position().X != float32(want) {
		t.Fatalf("card x = %v, want %v", card.Position().X, want)
	}
	if got := l.MinSize(nil).Height; got != (notifCardHeight+notifGap)/2 {
		t.Fatalf("slot height = %v, want half", got)
	}
}
