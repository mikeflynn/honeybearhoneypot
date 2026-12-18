package gui

// https://github.com/fyne-io/fyne

import (
	"bytes"
	"fmt"
	rand "math/rand/v2"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"charm.land/log/v2"
	"github.com/mikeflynn/honeybearhoneypot/internal/entity"
	"github.com/mikeflynn/honeybearhoneypot/internal/gui/assets"
	"github.com/mikeflynn/honeybearhoneypot/internal/honeypot"

	fyne "fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Version is the app version string shown in the About modal. It is set from
// main.go using the contents of the top-level VERSION file. To bump the
// version, edit /VERSION (and /FyneApp.toml to match).
var Version = "dev"

const (
	defaultWidth  = 800
	defaultHeight = 480
)

// overrideBear names a bear to show next ("" for none). It's set by the nose
// button on the Fyne main thread and consumed by the bear loop goroutine, so
// it's atomic; the loop uses CompareAndSwap so a button press that lands
// mid-iteration isn't overwritten.
var overrideBear atomic.Value // string

func init() { overrideBear.Store("") }

// emotion tracks how likely the bear is to emote. It's adjusted by the event
// goroutine and consumed by the bear loop goroutine.
type emotionState struct {
	mu     sync.Mutex
	factor int
}

var emotion = emotionState{factor: 1}

func (e *emotionState) add(delta int) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.factor += delta
	return e.factor
}

// roll reports whether r hits the current factor; a hit spends 10 points
// (floored at 1), matching the previous behavior.
func (e *emotionState) roll(r int) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	hit := r <= e.factor
	if hit {
		e.factor -= 10
		if e.factor < 0 {
			e.factor = 1
		}
	}
	return hit
}

// celebrate plays the victory celebration (force skips the cooldown). It's
// set up by StartGUI and must be called on the Fyne main thread.
var celebrate = func(event *entity.Event, force bool) {}

var (
	w         fyne.Window
	width     float32 = defaultWidth
	height    float32 = defaultHeight
	liveImage *canvas.Image
)

func StartGUI(fullscreen bool, overrideWidth, overrideHeight float32) {
	if overrideWidth != 0 {
		width = overrideWidth
	}

	if overrideHeight != 0 {
		height = overrideHeight
	}

	a := app.New()
	a.Settings().SetTheme(&touchTheme{})

	w = a.NewWindow("Honey Bear Honey Pot")

	currentBear := bears.GetBearByCategory("boot", "")
	if currentBear == nil {
		fmt.Println("Error loading boot bear")
		os.Exit(1)
	}

	buttonNose := widget.NewButton("", func() {
		overrideBear.Store(bears.GetBearByCategory("standard", "react").Name)
	})
	buttonNose.Importance = widget.LowImportance

	background := container.NewStack(
		showBear(currentBear),
		container.New(
			layout.NewGridLayoutWithColumns(3),
			layout.NewSpacer(),
			container.New(
				layout.NewGridLayoutWithRows(3),
				layout.NewSpacer(),
				buttonNose,
				layout.NewSpacer(),
			),
			layout.NewSpacer(),
		),
	)

	toolbarButtons := container.NewVBox(
		layout.NewSpacer(),
		broadcastButton(),
		aboutButton(),
		getAdminButton(),
	)
	functionToolbar := container.NewPadded(
		container.NewHBox(
			layout.NewSpacer(),
			toolbarButtons,
		),
	)

	statCurrentUsers := canvas.NewText("----", theme.Color(theme.ColorNameForeground))
	statCurrentUsers.TextStyle.Monospace = true
	statTotalUsers := canvas.NewText("----", theme.Color(theme.ColorNameForeground))
	statTotalUsers.TextStyle.Monospace = true
	status := container.NewVBox(
		textLabel("NOW", 12),
		statCurrentUsers,
		textLabel("ALL TIME", 12),
		statTotalUsers,
	)

	dataOverlays := container.NewPadded(
		container.NewHBox(
			layout.NewSpacer(),
			container.NewVBox(
				container.NewStack(
					canvas.NewRectangle(theme.Color(theme.ColorNameOverlayBackground)),
					container.NewPadded(
						status,
					),
				),
				layout.NewSpacer(),
			),
		),
	)

	feed := newNotificationFeed(5, 30*time.Second)

	notificationsScroll := container.NewVScroll(feed.box)
	notificationsScroll.SetMinSize(fyne.NewSize(260, 1))

	// The bear on screen right now. Only touched on the main thread.
	shownBear := currentBear

	mouth := newMouthAnimator()
	talkViews := map[string]*talkingView{} // by bear name

	cel := newCelebration()
	celebrate = func(event *entity.Event, force bool) {
		ret := bears.GetBear("Cool")
		started := cel.Play(shownBear, ret, event, force, func() {
			// The celebration ends with ret filling the screen; leave it there.
			if img := showBear(ret); img != nil {
				background.Objects[0] = img
				background.Refresh()
				shownBear = ret
			}
		})
		if !started {
			return
		}
		// Calm the face down first: the bear sets off looking happy.
		mouth.Stop()
		if happy := bears.GetBear(closedMouthBear); shownBear != happy {
			if img := showBear(happy); img != nil {
				background.Objects[0] = img
				background.Refresh()
				shownBear = happy
			}
		}
	}

	if DebugUI {
		toolbarButtons.Objects = append(
			[]fyne.CanvasObject{toolbarButtons.Objects[0], debugButton(debugActions{
				notify:    feed.Add,
				expireAll: feed.ExpireAll,
				celebrate: func(e *entity.Event) { celebrate(e, true) },
				showBear:  func(name string) { overrideBear.Store(name) },
			})},
			toolbarButtons.Objects[1:]...,
		)
	}

	w.SetContent(container.New(
		layout.NewStackLayout(),
		background,
		dataOverlays,
		container.NewPadded(
			container.NewHBox(
				notificationsScroll,
				layout.NewSpacer(),
			),
		),
		functionToolbar,
		cel.root,
	))

	// Pot Event Channel
	eventChan := entity.EventSubscribe("notifications")

	go func() {
		for {
			select {
			case event := <-eventChan:
				if event == nil {
					break
				}

				fyne.Do(func() {
					feed.Add(event)
					if event.Type == "taskCompleted" {
						celebrate(event, false)
					}
				})

				log.Debug(
					"Event: ",
					"User", event.User,
					"Host", event.Host,
					"App", event.App,
					"Source", event.Source,
					"Type", event.Type,
					"Action", event.Action,
					"Timestamp", event.Timestamp,
				)

				log.Debug("Emotion Status:", "factor", emotion.add(1))
			case <-time.After(60 * time.Second):
				log.Debug("Emotion Status:", "factor", emotion.add(-1))
			}
		}
	}()

	// UI update loop
	go func() {
		cat := "standard"
		subcat := []string{"idle", "talk"}
		var talkResetAt time.Time // when talking bears become eligible again
		skipFrames := 0

		for {
			loopWait := time.Duration(2 * time.Second) // Default wait in seconds

			// Re-enable talking bears 30s after one was shown. (Checked here
			// instead of in a timer goroutine so subcat is only touched by
			// this goroutine.)
			if !talkResetAt.IsZero() && time.Now().After(talkResetAt) {
				subcat = []string{"idle", "talk"}
				talkResetAt = time.Time{}
			}

			override := overrideBear.Load().(string)

			var newBear *Bear
			if override != "" {
				newBear = bears.GetBear(override)
			} else {
				if skipFrames > 0 {
					skipFrames--
				} else {
					if shouldShowEmotion() {
						newBear = bears.GetBearByCategory("emote", "")
					} else {
						newBear = bears.GetBearByCategory(cat, subcat...)

						if newBear.SubCategory == "talk" {
							subcat = []string{"idle"}
							talkResetAt = time.Now().Add(30 * time.Second)
						}
					}

					skipFrames = newBear.SkipFrames // Get the skip frames for the new bear
				}
			}

			if newBear == nil {
				log.Debug("No bear found. Using current bear.")
				newBear = currentBear
			} else {
				if override == "" && currentBear.Category != newBear.Category {
					// Show the new bear after the glitch, unless the nose
					// button set an override since we read it.
					overrideBear.CompareAndSwap(override, newBear.Name)
					log.Debug("Loading glitch bear")
					newBear = bears.GetBearByCategory("glitch", "")

					loopWait = time.Duration(600 * time.Millisecond) // Brief wait for the glitch bear
				} else {
					currentBear = newBear                     // Set the current bear to the new bear
					overrideBear.CompareAndSwap(override, "") // Consume the override we showed
				}
			}

			// Talking bears get a closed-mouth frame; making it decodes
			// images, so do it here rather than on the main thread.
			mouthPatch := loadMouthPatch(newBear)

			fyne.Do(func() {
				// Update the current user count
				statCurrentUsers.Text = fmt.Sprintf("%05d", honeypot.StatActiveUsers())
				statTotalUsers.Text = fmt.Sprintf("%05d", honeypot.StatUsersAllTime())

				status.Objects = []fyne.CanvasObject{
					textLabel("NOW", 12),
					statCurrentUsers,
					textLabel("ALL TIME", 12),
					statTotalUsers,
				}

				// Update the tunnel button
				tunnelStatus := tunnelStatus()
				if tunnelStatus != nil {
					// Prepend the tunnel status to the status.Objects
					status.Objects = append([]fyne.CanvasObject{tunnelStatus, separator()}, status.Objects...)
				}

				dataOverlays.Refresh()

				// Update the bear, unless the celebration has the screen.
				// Images are cached per bear, so only swap/refresh when it changed.
				var view fyne.CanvasObject
				var talking *talkingView
				if img := showBear(newBear); img != nil {
					view = img
					if mouthPatch != nil {
						talking = talkViews[newBear.Name]
						if talking == nil {
							talking = newTalkingView(img, mouthPatch)
							talkViews[newBear.Name] = talking
						}
						view = talking.view
					}
				}
				if view != nil && !cel.playing && background.Objects[0] != view {
					background.Objects[0] = view
					background.Refresh()
					shownBear = newBear
					if talking != nil {
						mouth.Start(talking)
					} else {
						mouth.Stop()
					}
				}

				// Prevent layout-driven window growth (e.g. from notification content width)
				if s := w.Canvas().Size(); s.Width > width || s.Height > height {
					w.Resize(fyne.NewSize(width, height))
				}
			})

			time.Sleep(loopWait)
		}
	}()

	w.Resize(fyne.NewSize(width, height)) // 1280x720 is the default size
	//w.SetFixedSize(true) // Don't allow resizing
	w.SetFullScreen(fullscreen) // Inital full screen state
	w.SetPadded(false)
	w.ShowAndRun()

	// Cleanup
	entity.EventUnsubscribe("notifications")
}

func textLabel(text string, fontSize int) *canvas.Text {
	label := canvas.NewText(text, theme.Color(theme.ColorNameForeground))
	label.TextSize = float32(fontSize)
	label.TextStyle = fyne.TextStyle{Bold: true}

	return label
}

func separator() *canvas.Rectangle {
	sep := canvas.NewRectangle(theme.Color(theme.ColorNameDisabled))
	sep.SetMinSize(fyne.NewSize(1, 1))
	sep.Resize(fyne.NewSize(1, 20))

	return sep
}

func showBear(bear *Bear) *canvas.Image {
	if bear == nil {
		return nil
	}

	image := bear.GetImage()
	if image == nil {
		return nil
	}

	image.SetMinSize(fyne.NewSize(width, height))
	image.Move(fyne.NewPos(0, 0))

	return image
}

func shouldShowEmotion() bool {
	max := (honeypot.StatActiveUsers() * 3) + (honeypot.StatMaxUsers() * 2)
	if max == 0 {
		return false
	}
	r := rand.IntN(max)
	log.Debug("Bear update:", "max", max, "r", r)

	return emotion.roll(r)
}

func aboutButton() *widget.Button {
	var logo *canvas.Image

	logoData, err := assets.Images.ReadFile("qr.png")
	if err != nil {
		fmt.Println("Error loading logo:", err)
		return nil
	}

	logo = canvas.NewImageFromReader(bytes.NewReader(logoData), "qr")
	logo.FillMode = canvas.ImageFillStretch
	logo.SetMinSize(fyne.NewSize(300, 300))

	link, _ := url.Parse("https://honeybear.hydrox.fun")

	aboutButton := widget.NewButtonWithIcon("", theme.HelpIcon(), func() {
		var aboutPopup *widget.PopUp
		aboutPopup = widget.NewModalPopUp(
			container.NewVBox(
				container.NewHBox(
					widget.NewLabel("Honey Bear Honey Pot: v"+Version),
					layout.NewSpacer(),
					widget.NewButtonWithIcon("", theme.WindowCloseIcon(), func() {
						aboutPopup.Hide()
					}),
				),
				container.NewHBox(
					logo,
					container.NewVBox(
						widget.NewRichTextWithText("Questions?\nCheck out the website\nfor answers, build process,\nand how to connect!"),
						widget.NewSeparator(),
						widget.NewHyperlink("honeybear.hydrox.fun", link),
					),
				),
			),
			w.Canvas(),
		)
		aboutPopup.Show()
	})
	aboutButton.Importance = widget.LowImportance

	return aboutButton
}

func tunnelStatus() *canvas.Image {
	status := honeypot.StatTunnelActive()
	if status == -1 {
		return nil
	}

	if status == 1 {
		if liveImage == nil {
			liveBytes, err := assets.Images.ReadFile("live.png")
			if err != nil {
				fmt.Println("Error loading logo:", err)
				return canvas.NewImageFromResource(theme.ErrorIcon())
			}

			liveImage = canvas.NewImageFromReader(bytes.NewReader(liveBytes), "live")
			liveImage.FillMode = canvas.ImageFillStretch
			liveImage.SetMinSize(fyne.NewSize(20, 25))
		}

		return liveImage
	}

	return nil
}

func maxStringLen(s string, l int) string {
	if len(s) > l {
		return s[:l-3] + "..."
	}

	return s
}

func maxLineLen(s string, l int) []string {
	if len(s) <= l {
		return []string{s}
	}

	result := []string{}
	currentLine := ""

	for _, word := range bytes.Fields([]byte(s)) {
		if len(currentLine)+len(word)+1 > l {
			result = append(result, currentLine)
			currentLine = string(word)
		} else {
			if currentLine != "" {
				currentLine += " "
			}
			currentLine += string(word)
		}
	}

	if currentLine != "" {
		result = append(result, currentLine)
	}

	return result
}
