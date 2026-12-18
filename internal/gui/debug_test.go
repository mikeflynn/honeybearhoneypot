package gui

import (
	"testing"

	fyne "fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/mikeflynn/honeybearhoneypot/internal/entity"
)

type debugRecorder struct {
	notified   []*entity.Event
	expired    int
	celebrated []*entity.Event
	bears      []string
	hidden     int
}

func (r *debugRecorder) actions() debugActions {
	return debugActions{
		notify:    func(e *entity.Event) { r.notified = append(r.notified, e) },
		expireAll: func() { r.expired++ },
		celebrate: func(e *entity.Event) { r.celebrated = append(r.celebrated, e) },
		showBear:  func(name string) { r.bears = append(r.bears, name) },
	}
}

// findButton returns the button labeled text anywhere in obj.
func findButton(t *testing.T, obj fyne.CanvasObject, text string) *widget.Button {
	t.Helper()
	var found *widget.Button
	var walk func(fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		switch v := o.(type) {
		case *widget.Button:
			if v.Text == text {
				found = v
			}
		case *fyne.Container:
			for _, c := range v.Objects {
				walk(c)
			}
		}
	}
	walk(obj)
	if found == nil {
		t.Fatalf("no %q button in the debug panel", text)
	}
	return found
}

func findSelect(obj fyne.CanvasObject) *widget.Select {
	if s, ok := obj.(*widget.Select); ok {
		return s
	}
	if c, ok := obj.(*fyne.Container); ok {
		for _, o := range c.Objects {
			if s := findSelect(o); s != nil {
				return s
			}
		}
	}
	return nil
}

func TestDebugPanelTriggers(t *testing.T) {
	test.NewTempApp(t)
	r := &debugRecorder{}
	panel := debugPanel(r.actions(), func() { r.hidden++ })

	for _, label := range []string{"Login", "Command", "Long cmd", "CTF task"} {
		test.Tap(findButton(t, panel, label))
	}
	wantTypes := []string{"login", "typed", "typed", "taskCompleted"}
	if len(r.notified) != len(wantTypes) {
		t.Fatalf("got %d notifications, want %d", len(r.notified), len(wantTypes))
	}
	for i, e := range r.notified {
		if e.Type != wantTypes[i] || e.User != "debug" {
			t.Fatalf("notification %d = %+v, want type %s from debug", i, e, wantTypes[i])
		}
	}
	if r.notified[0].Action == r.notified[1].Action {
		t.Fatal("debug notifications should be numbered so they're distinguishable")
	}

	test.Tap(findButton(t, panel, "Burst ×6"))
	if len(r.notified) != 10 {
		t.Fatalf("after burst got %d notifications, want 10", len(r.notified))
	}

	test.Tap(findButton(t, panel, "Expire all"))
	if r.expired != 1 {
		t.Fatalf("expireAll ran %d times", r.expired)
	}

	test.Tap(findButton(t, panel, "Victory"))
	if len(r.celebrated) != 1 || r.celebrated[0].Type != "taskCompleted" || r.hidden != 1 {
		t.Fatalf("celebration: %+v, panel hidden %d times", r.celebrated, r.hidden)
	}

	sel := findSelect(panel)
	if sel == nil {
		t.Fatal("no bear picker in the debug panel")
	}
	if len(sel.Options) != len(bears) {
		t.Fatalf("bear picker has %d options, want %d", len(sel.Options), len(bears))
	}
	sel.SetSelected("Cool")
	sel.SetSelected("Cool") // the same bear again still fires
	if len(r.bears) != 2 || r.bears[0] != "Cool" || r.bears[1] != "Cool" {
		t.Fatalf("bears shown = %v, want [Cool Cool]", r.bears)
	}
}

func TestFeedExpireAll(t *testing.T) {
	f, _ := newTestFeed(t, 5)
	f.Add(ev(1))
	f.Add(ev(2))
	f.Add(ev(3))
	f.ExpireAll()
	if len(f.items) != 0 || len(f.box.Objects) != 0 {
		t.Fatalf("after ExpireAll: %d items, %d objects", len(f.items), len(f.box.Objects))
	}
}
