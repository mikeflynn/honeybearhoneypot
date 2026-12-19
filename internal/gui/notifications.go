package gui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	fyne "fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"github.com/mikeflynn/honeybearhoneypot/internal/entity"
)

const (
	notifCardWidth = 240
	notifGap       = 8 // vertical space below each card

	// Card text. Each card is as tall as its text; long actions wrap to
	// fit the width and stop at notifMaxLines, the last ending in "…".
	notifPad         = 10 // inside the card's edge
	notifHeaderSize  = 16
	notifActionSize  = 15
	notifLineSpacing = 1
	notifMaxLines    = 3 // of the action

	notifOpen     = 160 * time.Millisecond // open a gap at the top
	notifSlideIn  = 380 * time.Millisecond // slide the card into the gap
	notifFlash    = 900 * time.Millisecond // highlight fading to the resting color
	notifSlideOut = 280 * time.Millisecond // slide off the left edge
	notifCollapse = 180 * time.Millisecond // close the gap it leaves
)

var (
	notifRestColor  = color.NRGBA{A: 95}
	notifFlashColor = color.NRGBA{R: 0xf5, G: 0xb8, B: 0x3d, A: 0xe6}
)

// notificationFeed shows recent events as cards. A new card opens a gap at
// the top and slides in from the left with a brief highlight; a card that
// expires or is pushed past maxLength slides back out and its gap closes.
//
// Cards persist between updates (rather than being rebuilt) so they can
// animate. Every method must run on the Fyne main thread: use fyne.Do from
// other goroutines.
type notificationFeed struct {
	box       *fyne.Container
	items     []*notifItem // newest first, including cards still leaving
	maxLength int
	maxAge    time.Duration

	// after runs fn on the main thread after d. Tests replace it.
	after func(d time.Duration, fn func())
}

type notifItem struct {
	event   *entity.Event
	slot    *fyne.Container
	layout  *slideLayout
	leaving bool
	anim    *fyne.Animation // the running enter/leave animation
}

func newNotificationFeed(maxLength int, maxAge time.Duration) *notificationFeed {
	return &notificationFeed{
		box:       container.New(&feedLayout{}),
		maxLength: maxLength,
		maxAge:    maxAge,
		after: func(d time.Duration, fn func()) {
			time.AfterFunc(d, func() { fyne.Do(fn) })
		},
	}
}

// Add shows a card for event at the top of the feed.
func (f *notificationFeed) Add(event *entity.Event) {
	card, bg, h := notificationCard(event)
	l := &slideLayout{hidden: 1, height: h}
	item := &notifItem{event: event, slot: container.New(l, card), layout: l}

	f.items = append([]*notifItem{item}, f.items...)
	f.box.Objects = append([]fyne.CanvasObject{item.slot}, f.box.Objects...)
	f.box.Refresh()

	f.run(item, notifOpen, fyne.AnimationEaseOut, func(p float32) {
		l.reveal = p
		f.box.Refresh()
		if p == 1 && !item.leaving {
			f.run(item, notifSlideIn, fyne.AnimationEaseOut, func(p float32) {
				l.hidden = 1 - p
				item.slot.Refresh()
			})
		}
	})

	bg.FillColor = notifFlashColor
	canvas.NewColorRGBAAnimation(notifFlashColor, notifRestColor, notifFlash, func(c color.Color) {
		bg.FillColor = c
		bg.Refresh()
	}).Start()

	active := 0
	for _, it := range f.items {
		if it.leaving {
			continue
		}
		if active++; active > f.maxLength {
			f.leave(it)
		}
	}

	f.after(f.maxAge, func() { f.leave(item) })
}

// ExpireAll sends every card out now, as if it had expired.
func (f *notificationFeed) ExpireAll() {
	for _, it := range append([]*notifItem(nil), f.items...) {
		f.leave(it)
	}
}

// leave slides a card out, closes its gap, then removes it. Calling it on a
// card that is already leaving does nothing.
func (f *notificationFeed) leave(item *notifItem) {
	if item.leaving {
		return
	}
	item.leaving = true
	l := item.layout

	// Start from wherever the card is now, in case it hasn't finished entering.
	fromHidden, fromReveal := l.hidden, l.reveal
	f.run(item, notifSlideOut, fyne.AnimationEaseIn, func(p float32) {
		l.hidden = fromHidden + (1-fromHidden)*p
		item.slot.Refresh()
		if p == 1 {
			f.run(item, notifCollapse, fyne.AnimationEaseInOut, func(p float32) {
				l.reveal = fromReveal * (1 - p)
				f.box.Refresh()
				if p == 1 {
					f.remove(item)
				}
			})
		}
	})
}

func (f *notificationFeed) remove(item *notifItem) {
	for i, it := range f.items {
		if it == item {
			f.items = append(f.items[:i], f.items[i+1:]...)
			break
		}
	}
	f.box.Remove(item.slot)
}

// run replaces the item's current animation with a new one.
func (f *notificationFeed) run(item *notifItem, d time.Duration, curve fyne.AnimationCurve, tick func(float32)) {
	if item.anim != nil {
		item.anim.Stop()
	}
	a := fyne.NewAnimation(d, tick)
	a.Curve = curve
	item.anim = a
	a.Start()
}

// slideLayout places a card (height tall) inside its slot. hidden slides
// the card left (0 = in place, 1 = fully past the left edge, where the
// scroll container clips it); reveal scales how much height the slot takes
// in the feed.
type slideLayout struct {
	hidden float32
	reveal float32
	height float32
}

func (l *slideLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objects {
		o.Resize(fyne.NewSize(size.Width, l.height))
		o.Move(fyne.NewPos(-l.hidden*(size.Width+notifGap), 0))
	}
}

func (l *slideLayout) MinSize(_ []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(notifCardWidth, (l.height+notifGap)*l.reveal)
}

// feedLayout stacks slots vertically with no padding of its own (each slot
// includes its gap), so opening and closing gaps animate smoothly.
type feedLayout struct{}

func (feedLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	y := float32(0)
	for _, o := range objects {
		h := o.MinSize().Height
		o.Move(fyne.NewPos(0, y))
		o.Resize(fyne.NewSize(size.Width, h))
		y += h
	}
}

func (feedLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	s := fyne.NewSize(notifCardWidth, 0)
	for _, o := range objects {
		m := o.MinSize()
		s.Width = fyne.Max(s.Width, m.Width)
		s.Height += m.Height
	}
	return s
}

// notificationCard builds the card for one event, returning it, its
// background (so the caller can animate its color) and its height.
func notificationCard(event *entity.Event) (*fyne.Container, *canvas.Rectangle, float32) {
	bg := canvas.NewRectangle(notifRestColor)
	bg.CornerRadius = 10

	bold := fyne.TextStyle{Bold: true}
	width := float32(notifCardWidth - 2*notifPad)
	text := func(s string, size float32) *canvas.Text {
		t := canvas.NewText(s, color.White)
		t.TextSize = size
		t.TextStyle = bold
		return t
	}

	from := fmt.Sprintf("%s@%s", event.User, event.Host)
	lines := []fyne.CanvasObject{text(truncateToWidth(from, notifHeaderSize, bold, width), notifHeaderSize)}

	prompt := ">"
	if event.Type == "taskCompleted" {
		prompt = "🎉"
	} else if event.Type == "login" {
		prompt = "👤"
	}
	action := fmt.Sprintf("%s %s", prompt, event.Action)
	for _, line := range wrapToWidth(action, notifActionSize, bold, width, notifMaxLines) {
		lines = append(lines, text(line, notifActionSize))
	}

	content := container.New(layout.NewCustomPaddedVBoxLayout(notifLineSpacing), lines...)
	h := content.MinSize().Height + 2*notifPad
	return container.New(notifLayout{height: h}, bg, content), bg, h
}

// notifLayout stretches the background over the card and insets the text.
// It reports a fixed MinSize regardless of content, preventing notification
// items from growing the VScroll's reported min-width through the parent
// layout chain.
type notifLayout struct {
	height float32
}

func (notifLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	objects[0].Move(fyne.NewPos(0, 0))
	objects[0].Resize(size)
	objects[1].Move(fyne.NewPos(notifPad, notifPad))
	objects[1].Resize(fyne.NewSize(size.Width-2*notifPad, size.Height-2*notifPad))
}

func (l notifLayout) MinSize(_ []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(notifCardWidth, l.height)
}

func textWidth(s string, size float32, style fyne.TextStyle) float32 {
	return fyne.MeasureText(s, size, style).Width
}

// truncateToWidth shortens s to fit width, ending it with "…" if it had to.
func truncateToWidth(s string, size float32, style fyne.TextStyle, width float32) string {
	if textWidth(s, size, style) <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && textWidth(string(r)+"…", size, style) > width {
		r = r[:len(r)-1]
	}
	return strings.TrimRight(string(r), " ") + "…"
}

// wrapToWidth breaks s into lines that fit width: at spaces where it can,
// and inside words too long for a line on their own (long URLs, base64).
// Past maxLines, the last line ends in "…".
func wrapToWidth(s string, size float32, style fyne.TextStyle, width float32, maxLines int) []string {
	fits := func(line string) bool { return textWidth(line, size, style) <= width }
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		if line != "" && fits(line+" "+word) {
			line += " " + word
			continue
		}
		r := []rune(word)
		if line != "" && !fits(word) {
			// It'll be broken anyway, so start it on this line.
			n := len(r) - 1
			for n > 0 && !fits(line+" "+string(r[:n])) {
				n--
			}
			if n >= 3 {
				line += " " + string(r[:n])
				r = r[n:]
			}
		}
		if line != "" {
			lines = append(lines, line)
			line = ""
		}
		// Break a word that won't fit on a line of its own.
		for !fits(string(r)) {
			n := len(r) - 1
			for n > 1 && !fits(string(r[:n])) {
				n--
			}
			lines = append(lines, string(r[:n]))
			r = r[n:]
		}
		line = string(r)
	}
	if line != "" {
		lines = append(lines, line)
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		lines[maxLines-1] = truncateToWidth(lines[maxLines-1]+" …", size, style, width)
	}
	return lines
}
