package gui

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	fyne "fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"github.com/mikeflynn/honeybearhoneypot/internal/entity"
)

var celebSize = fyne.NewSize(800, 480)

func near(a, b float64) bool { return math.Abs(a-b) < 0.01 }

// At the start and the end the head is exactly the face on screen: the
// face template fills the window.
func TestCelebrationStartsAndEndsAsTheFaceOnScreen(t *testing.T) {
	s := newStage(celebSize)
	hx, hy := s.home()
	for _, tc := range []struct {
		t      float64
		ret    bool
		reason string
	}{{0, false, "start"}, {celebTotal, true, "end"}} {
		f := celebrationFrame(tc.t, celebSize).Figure
		if f.Pose != poseStand || f.Return != tc.ret {
			t.Fatalf("%s: pose %v return %v", tc.reason, f.Pose, f.Return)
		}
		if !near(f.AX, hx) || !near(f.AY, hy) || !near(f.SX, s.sx0) || !near(f.SY, s.sy0) {
			t.Fatalf("%s: figure %+v, want the template filling the window", tc.reason, f)
		}
		// The face part of the head lands exactly on the window.
		head := f.place(headArt)
		faceX := float64(head.X) + float64(-headArt.X-headAnchorX)*f.SX
		faceY := float64(head.Y) + float64(-headArt.Y-headAnchorY)*f.SY
		if !near(faceX, 0) || !near(faceY, 0) {
			t.Fatalf("%s: face top-left at (%v, %v), want (0, 0)", tc.reason, faceX, faceY)
		}
	}
}

// The head shape must cover the whole window while the face fills it, or
// the corners would show the starfield.
func TestHeadCoversTheScreenAtFullSize(t *testing.T) {
	for _, c := range [][2]float64{{0, 0}, {templateW, 0}, {0, templateH}, {templateW, templateH}} {
		x, y := (c[0]-headAnchorX)/headRX, (c[1]-headAnchorY)/headRY
		if x*x+y*y > 1 {
			t.Fatalf("template corner %v is outside the head", c)
		}
	}
}

func TestCelebrationStepsBackThenFlies(t *testing.T) {
	s := newStage(celebSize)
	prev := math.Inf(1)
	for ms := int(tLeanEnd * 1000); ms <= int(tBackEnd*1000); ms += 20 {
		f := celebrationFrame(float64(ms)/1000, celebSize).Figure
		if f.SX > prev+1e-9 {
			t.Fatalf("t=%dms: bear got bigger while stepping back", ms)
		}
		prev = f.SX
	}
	f := celebrationFrame(tBackEnd, celebSize).Figure
	if !near(f.SX, s.kStand*s.sx0) {
		t.Fatalf("after stepping back scale %v, want standing %v", f.SX, s.kStand*s.sx0)
	}
	// The whole standing bear is on screen.
	whole := f.place(rect{standArt.X, standTopY, standArt.W, standFeetY - standTopY})
	if whole.X < 0 || whole.Y < 0 || whole.X+whole.W > celebSize.Width || whole.Y+whole.H > celebSize.Height {
		t.Fatalf("standing bear %+v doesn't fit the %v window", whole, celebSize)
	}
	if p := celebrationFrame(tLaunch+0.01, celebSize).Figure.Pose; p != poseFly {
		t.Fatalf("pose after launch = %v, want flying", p)
	}
}

func TestCelebrationFlightLapsAndLanding(t *testing.T) {
	s := newStage(celebSize)
	wraps := 0
	prevX := math.Inf(-1)
	var sizes []float64
	for ms := int(tLaunch*1000) + 1; ms < int(tFlyEnd*1000); ms += 10 {
		f := celebrationFrame(float64(ms)/1000, celebSize).Figure
		if f.AX < prevX-float64(celebSize.Width)/2 {
			wraps++
			sizes = append(sizes, f.SX)
		}
		prevX = f.AX
		if f.Pose != poseFly {
			t.Fatalf("t=%dms: not flying", ms)
		}
	}
	if wraps != 3 {
		t.Fatalf("bear came back in from the left %d times, want 3", wraps)
	}
	if !(sizes[0] > sizes[1]) {
		t.Fatalf("the fly-by (%v) should be bigger than the far pass (%v)", sizes[0], sizes[1])
	}

	land := celebrationFrame(tFlyEnd, celebSize).Figure
	ax, ay := s.standing(s.kStand)
	if land.Pose != poseStand || !near(land.AX, ax) || !near(land.SX, s.kStand*s.sx0) || land.AY > ay+1e-6 {
		t.Fatalf("landed as %+v, want standing in the middle", land)
	}
	if f := celebrationFrame(tShades+0.1, celebSize).Figure; !f.Return || f.Frame != standCheer {
		t.Fatalf("after the sunglasses: %+v, want the returning face, cheering", f)
	}
}

func visibleSegments(f celebFrame) int {
	n := 0
	for _, s := range f.Trail {
		if s.Visible {
			n++
		}
	}
	return n
}

func TestCelebrationRainbowGrowsAndRetracts(t *testing.T) {
	if n := visibleSegments(celebrationFrame(tLaunch, celebSize)); n != 0 {
		t.Fatalf("rainbow has %d segments at takeoff, want 0", n)
	}
	mid := celebrationFrame((tLap1End+tLap2End)/2, celebSize)
	if n := visibleSegments(mid); n < trailSamples/2 {
		t.Fatalf("rainbow has %d segments mid-flight, want most of %d", n, trailSamples-1)
	}
	if n := visibleSegments(celebrationFrame(tFlyEnd-0.01, celebSize)); n > 2 {
		t.Fatalf("rainbow has %d segments as the bear lands, want it reeled in", n)
	}

	// The newest segment leaves from the bear's rear.
	f := celebrationFrame(tLap0End+0.5, celebSize)
	rear := f.Figure.AX + rainbowX*f.Figure.SX
	if first := f.Trail[0]; !first.Visible || math.Abs(float64(first.X)-rear) > float64(first.W)+float64(first.Band) {
		t.Fatalf("newest segment %+v, rear of the bear at %v", first, rear)
	}
}

func TestCelebrationPlateDropsSlamsAndLeaves(t *testing.T) {
	s := newStage(celebSize)
	base := s.plateRect().Y
	at := func(t float64) (bool, float32) {
		f := celebrationFrame(t, celebSize)
		return f.Plate, f.PlateY
	}
	if on, _ := at(tLaunch); on {
		t.Fatal("plate on screen before it drops")
	}
	// It falls, speeding up, from above the screen.
	_, y0 := at(tPlateDrop + 0.01)
	_, y1 := at(tPlateDrop + plateFall*0.5)
	_, y2 := at(tPlateDrop + plateFall*0.9)
	if y0 >= 0 || !(y1 > y0 && y2 > y1) || y2-y1 < y1-y0 {
		t.Fatalf("fall %v %v %v: want accelerating from above the screen", y0, y1, y2)
	}
	// Then it stays dead still, right where it belongs, while the bear flies.
	for _, tt := range []float64{tPlateSlam + 0.4, tLap1End, tPlateLeave - 0.01} {
		if on, y := at(tt); !on || y != base {
			t.Fatalf("at %.2f plate on=%v y=%v, want still at %v", tt, on, y, base)
		}
	}
	// It slams: dust and a shake.
	f := celebrationFrame(tPlateSlam+0.05, celebSize)
	dust := 0
	for _, p := range f.Dust {
		if p.Visible {
			dust++
		}
	}
	if dust < dustCount/2 || (f.ShakeX == 0 && f.ShakeY == 0) {
		t.Fatalf("slam: %d dust, shake %v,%v", dust, f.ShakeX, f.ShakeY)
	}
	// And it's gone by the landing.
	if on, _ := at(tFlyEnd); on {
		t.Fatal("plate still on screen at the landing")
	}
}

func TestBuildPlate(t *testing.T) {
	img, err := buildPlate(celebSize, bannerText)
	if err != nil {
		t.Fatal(err)
	}
	r := newStage(celebSize).plateRect()
	if img.Bounds().Dx() != int(math.Ceil(float64(r.W)*plateQ)) {
		t.Fatalf("plate %v for %v", img.Bounds(), r)
	}
	// Mostly steel with plenty of dark stamped letters across the middle.
	dark, steel := 0, 0
	mid := int(float64(img.Bounds().Dy()) / (1 + plateShadow) / 2)
	for x := 0; x < img.Bounds().Dx(); x++ {
		c := img.RGBAAt(x, mid)
		switch {
		case c.R < 0x40 && c.A == 0xff:
			dark++
		case c.R > 0x80:
			steel++
		}
	}
	if dark < img.Bounds().Dx()/6 || steel < img.Bounds().Dx()/4 {
		t.Fatalf("across the middle: %d dark, %d steel of %d", dark, steel, img.Bounds().Dx())
	}
}

func TestStarScrollMatchesSpeed(t *testing.T) {
	// starScroll is the integral of starSpeed.
	sum := 0.0
	const dt = 0.0005
	for x := 0.0; x < celebTotal; x += dt {
		sum += starSpeed(x+dt/2) * dt
		if got := starScroll(x + dt); math.Abs(got-sum) > 0.002 {
			t.Fatalf("starScroll(%v) = %v, integral of speed = %v", x+dt, got, sum)
		}
	}
}

func TestBuildHeadKeepsTheFace(t *testing.T) {
	face, err := decodeBear(bears.GetBear("Happy"))
	if err != nil {
		t.Fatal(err)
	}
	const q = 0.25
	head := buildHead(face, samplePalette(face), q)

	// The middle of the face is the face's own pixel.
	hx, hy := int(-headArt.X*q), int(-headArt.Y*q)
	got := head.RGBAAt(hx, hy)
	wr, wg, wb, _ := face.At(headAnchorX, headAnchorY).RGBA()
	if d := math.Abs(float64(got.R)-float64(wr>>8)) + math.Abs(float64(got.G)-float64(wg>>8)) + math.Abs(float64(got.B)-float64(wb>>8)); d > 30 {
		t.Fatalf("head center %v, face center %v %v %v", got, wr>>8, wg>>8, wb>>8)
	}
	// Outside the head is transparent; the ears are there.
	if c := head.RGBAAt(0, head.Bounds().Dy()-1); c.A != 0 {
		t.Fatalf("bottom-left corner %v, want transparent", c)
	}
	earX, earYpx := int((-earOffsetX-headArt.X)*q), int((earY-headArt.Y)*q)
	if c := head.RGBAAt(earX, earYpx); c.A != 0xff {
		t.Fatalf("ear center %v, want opaque", c)
	}
}

func TestMipChainHalves(t *testing.T) {
	face, _ := decodeBear(bears.GetBear("Happy"))
	chain := mipChain(buildHead(face, samplePalette(face), 0.2), 32)
	for i := 1; i < len(chain); i++ {
		if chain[i].Bounds().Dx() != chain[i-1].Bounds().Dx()/2 {
			t.Fatalf("level %d width %d, want half of %d", i, chain[i].Bounds().Dx(), chain[i-1].Bounds().Dx())
		}
	}
	if last := chain[len(chain)-1].Bounds().Dx(); last < 32 || last >= 64 {
		t.Fatalf("smallest level %d wide, want 32-63", last)
	}
}

func newTestCelebration(t *testing.T) (*celebration, *time.Time) {
	test.NewTempApp(t).Settings().SetTheme(&touchTheme{})
	c := newCelebration()
	c.background = func(prepare func() func()) { prepare()() }
	c.settle = 0
	now := time.Unix(1000, 0)
	c.now = func() time.Time { return now }
	return c, &now
}

func TestCelebrationPlayCooldown(t *testing.T) {
	c, now := newTestCelebration(t)
	happy, cool := bears.GetBear("Happy"), bears.GetBear("Cool")
	ev := &entity.Event{User: "alice", Action: "Completed CTF task: flag1 (+10 pts)"}

	done := 0
	onDone := func() { done++ }

	// The test driver runs animations straight to the end.
	if !c.Play(happy, cool, ev, false, onDone) {
		t.Fatal("first celebration didn't start")
	}
	if done != 1 || c.playing || c.root.Visible() {
		t.Fatalf("after finishing: done=%d playing=%v visible=%v", done, c.playing, c.root.Visible())
	}
	if c.subtitle.Text != "alice · flag1 (+10 pts)" {
		t.Fatalf("subtitle = %q", c.subtitle.Text)
	}

	if c.Play(happy, cool, ev, false, onDone) {
		t.Fatal("started again within the cooldown")
	}
	if !c.Play(happy, cool, ev, true, onDone) {
		t.Fatal("force didn't bypass the cooldown")
	}

	*now = now.Add(celebCooldown + time.Second)
	if !c.Play(happy, cool, ev, false, onDone) {
		t.Fatal("didn't start after the cooldown")
	}
	if done != 3 {
		t.Fatalf("onDone ran %d times, want 3", done)
	}
}

func TestCelebrationOneAtATime(t *testing.T) {
	c, _ := newTestCelebration(t)
	c.playing = true
	if c.Play(bears.GetBear("Happy"), bears.GetBear("Cool"), nil, true, nil) {
		t.Fatal("started while another was playing")
	}
}

func TestCelebrationAlwaysDepartsAsHappy(t *testing.T) {
	c, _ := newTestCelebration(t)
	c.background = func(prepare func() func()) {
		prepare() // make the art, but don't start
		c.playing = false
	}
	key := func(name string) string {
		return fmt.Sprintf("head/%s/%.0fx%.0f", bears.GetBear(name).File, width, height)
	}
	for _, name := range []string{"001", "Angry", "Talking - SSH"} {
		c.Play(bears.GetBear(name), bears.GetBear("Cool"), nil, true, nil)
		if _, ok := c.artCache[key(name)]; ok {
			t.Fatalf("made a flying head from %s", name)
		}
	}
	if _, ok := c.artCache[key("Happy")]; !ok {
		t.Fatal("the bear should set off as Happy")
	}
}

// TestWriteCelebrationFrames renders frames of the celebration over a bear
// with Fyne's software renderer, for eyeballing the animation:
//
//	CELEBRATION_FRAMES=/some/dir go test ./internal/gui -run TestWriteCelebrationFrames
//
// CELEBRATION_STEP sets the seconds between frames (default 0.25).
func TestWriteCelebrationFrames(t *testing.T) {
	dir := os.Getenv("CELEBRATION_FRAMES")
	if dir == "" {
		t.Skip("set CELEBRATION_FRAMES to a directory to write frames")
	}
	c, _ := newTestCelebration(t)
	bg := showBear(bears.GetBear("Happy"))
	win := test.NewWindow(container.NewStack(bg, c.root))
	defer win.Close()
	win.Resize(celebSize)

	art, err := c.prepareArt(bears.GetBear("Happy"), bears.GetBear("Cool"), celebSize)
	if err != nil {
		t.Fatal(err)
	}
	c.load(art, celebrationSubtitle(&entity.Event{User: "alice", Action: "Completed CTF task: flag1 (+10 pts)"}))
	c.root.Show()

	step := 0.25
	if s := os.Getenv("CELEBRATION_STEP"); s != "" {
		fmt.Sscan(s, &step)
	}
	for ts := 0.0; ts <= celebTotal+1e-9; ts += step {
		c.apply(ts)
		img := win.Canvas().Capture()
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("frame_%05.2f.png", ts)))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}
