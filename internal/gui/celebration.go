package gui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"sync"
	"time"

	"charm.land/log/v2"
	fyne "fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"github.com/mikeflynn/honeybearhoneypot/internal/entity"
)

// The victory celebration.
//
// The bear starts up close, filling the screen. It leans in, then takes
// three hopping steps back into space until you can see all of it, ears to
// feet. It crouches and launches (flash, shake, confetti, the stars streak
// past) and flies off trailing a rainbow and sparkles: once across the
// middle, once in a big close fly-by, once tiny and far away. It lands, gets
// its sunglasses in a flash and a ring of sparkles, cheers, and walks right
// back up to the screen until its face fills it again.
//
// celebrationFrame describes the screen at any moment as a pure function of
// time, so it can be tested without a window; celebration puts each frame
// on canvas objects.

// Timeline, in seconds from the start.
const (
	tLeanEnd  = 0.35 // leaned in toward the screen
	tBackEnd  = 2.35 // three steps back; the whole bear is in view
	tLaunch   = 2.75 // crouched, and off it goes
	tLap0End  = 3.55 // out the right side
	tLap1End  = 5.05 // the close fly-by
	tLap2End  = 7.35 // the far-away pass
	tFlyEnd   = 9.35 // landed in the middle
	tLandEnd  = 9.75 // landing squash
	tShades   = 9.85 // sunglasses on
	tCheerEnd = 10.6 // arms up

	celebTotal = 12.0 // walked back up to fill the screen
	stepCount  = 3    // steps back
	leanScale  = 1.1  // how far it leans in

	celebCooldown = 60 * time.Second // minimum gap between automatic celebrations
)

const (
	standHeightFrac = 0.62 // standing bear's height, as a fraction of the screen
	flyWidthFrac    = 0.32 // flying bear's width on a normal pass
	nearMul         = 1.9  // fly-by size, relative to a normal pass
	farMul          = 0.45 // far-away size

	slowFPS      = 30 // below this, suggest the lite animations
	sparkleLife  = 0.7
	confettiLife = 2.6

	bannerText = "FLAG CAPTURED!"
)

var (
	skyTop    = color.NRGBA{R: 0x0b, G: 0x10, B: 0x30, A: 0xff}
	skyBottom = color.NRGBA{R: 0x2a, G: 0x12, B: 0x50, A: 0xff}
	gold      = color.NRGBA{R: 0xff, G: 0xc8, B: 0x3d, A: 0xff}

	// The rainbow, top to bottom; also the banner colors.
	rainbowColors = [6]color.NRGBA{
		{R: 0xff, G: 0x1a, B: 0x1a, A: 0xff},
		{R: 0xff, G: 0x99, B: 0x00, A: 0xff},
		{R: 0xff, G: 0xee, B: 0x00, A: 0xff},
		{R: 0x33, G: 0xee, B: 0x22, A: 0xff},
		{R: 0x0a, G: 0x99, B: 0xff, A: 0xff},
		{R: 0x66, G: 0x33, B: 0xff, A: 0xff},
	}
	// Confetti and sparkle colors: the rainbow, then gold, then white.
	partyColors = append(rainbowColors[:], gold, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})
)

const (
	colorGold  = 6
	colorWhite = 7
)

type rect struct{ X, Y, W, H float32 }

type pose int

const (
	poseStand pose = iota
	poseFly
)

// figure is where the bear is: its anchor (the middle of its face) on
// screen and how many pixels a template unit is.
type figure struct {
	Pose   pose
	Frame  int
	Return bool // wearing the returning face (the sunglasses)
	AX, AY float64
	SX, SY float64
}

// place maps art bounds (in units around the anchor) to the screen.
func (f figure) place(art rect) rect {
	return rect{
		float32(f.AX + float64(art.X)*f.SX),
		float32(f.AY + float64(art.Y)*f.SY),
		float32(float64(art.W) * f.SX),
		float32(float64(art.H) * f.SY),
	}
}

// particle is a star, sparkle or piece of confetti. A sparkle is drawn as a
// plus sign centered on X,Y with arms W long and H thick.
type particle struct {
	Visible bool
	X, Y    float32
	W, H    float32
	Color   int // index into partyColors
}

type trailSegment struct {
	Visible bool
	X, Y, W float32
	Band    float32 // height of each of the 6 bands
}

type celebFrame struct {
	Figure   figure
	Trail    []trailSegment // newest first
	Stars    []particle
	Sparkles []particle
	Confetti []particle
	Plate    bool    // whether the banner plate is on screen
	PlateY   float32 // its top edge
	Dust     []particle
	Subtitle float32 // opacity
	Flash    float32 // opacity of the white flash
	ShakeX   float32
	ShakeY   float32
}

// detail is how much there is on screen: the number of each kind of
// particle, and the steel plate's resolution.
type detail struct {
	TrailSamples   int
	TrailInterval  float64 // seconds of flight between rainbow points
	SparkleTrail   int     // sparkles alive along the rainbow at once
	SparkleEvery   float64 // seconds between trail sparkles
	SparkleRing    int     // the burst when the sunglasses go on
	ConfettiLaunch int
	ConfettiShades int
	StarsFar       int
	StarsNear      int
	Dust           int
	PlateQ         float64 // pixels per dp in the plate image
}

var (
	fullDetail = detail{
		TrailSamples: 40, TrailInterval: 0.04,
		SparkleTrail: 12, SparkleEvery: 0.08, SparkleRing: 14,
		ConfettiLaunch: 90, ConfettiShades: 50,
		StarsFar: 36, StarsNear: 16,
		Dust:   26,
		PlateQ: 2,
	}
	// liteDetail moves about a third as many objects, for slow hardware:
	// the same rainbow length in fewer, longer pieces, and fewer of
	// everything else.
	liteDetail = detail{
		TrailSamples: 16, TrailInterval: 0.1,
		SparkleTrail: 5, SparkleEvery: 0.16, SparkleRing: 8,
		ConfettiLaunch: 30, ConfettiShades: 18,
		StarsFar: 16, StarsNear: 6,
		Dust:   10,
		PlateQ: 1,
	}
)

// LiteAnimations picks the lighter celebration; set it before StartGUI.
var LiteAnimations bool

func activeDetail() detail {
	if LiteAnimations {
		return liteDetail
	}
	return fullDetail
}

// objects is how many canvas objects the celebration moves per frame.
func (d detail) objects() int {
	return d.StarsFar + d.StarsNear + 6*(d.TrailSamples-1) + 2*(d.SparkleTrail+d.SparkleRing) +
		d.ConfettiLaunch + d.ConfettiShades + d.Dust
}

// stage holds the measurements for a screen size.
type stage struct {
	w, h, sx0, sy0 float64
	kStand, kMid   float64
	d              detail
}

func newStage(size fyne.Size, d detail) stage {
	w, h := float64(size.Width), float64(size.Height)
	return stage{
		d: d,
		w: w, h: h,
		sx0:    w / templateW,
		sy0:    h / templateH,
		kStand: standHeightFrac * templateH / (standFeetY - standTopY),
		kMid:   flyWidthFrac * templateW / (flyRightX - flyLeftX),
	}
}

// home is the anchor when the face fills the screen.
func (s stage) home() (float64, float64) { return headAnchorX * s.sx0, headAnchorY * s.sy0 }

// standing is the anchor that centers the standing bear at scale k.
func (s stage) standing(k float64) (float64, float64) {
	return s.w / 2, s.h/2 - (standFeetY+standTopY)/2*k*s.sy0
}

func (s stage) fig(p pose, frame int, ax, ay, k float64) figure {
	return figure{Pose: p, Frame: frame, AX: ax, AY: ay, SX: k * s.sx0, SY: k * s.sy0}
}

// squash scales the figure around its feet, which stay planted.
func (s stage) squash(f figure, sx, sy float64) figure {
	feet := f.AY + standFeetY*f.SY
	f.SX *= sx
	f.SY *= sy
	f.AY = feet - standFeetY*f.SY
	return f
}

// zoomAnchor interpolates the anchor between full screen (k=1) and
// standing (kStand) in step with the scale, so the zoom looks like the bear
// moving toward or away from the camera rather than sliding.
func (s stage) zoomAnchor(k float64) (float64, float64) {
	hx, hy := s.home()
	sx, sy := s.standing(s.kStand)
	a := (1 - k) / (1 - s.kStand)
	return hx + (sx-hx)*a, hy + (sy-hy)*a
}

func lerp(a, b, p float64) float64 { return a + (b-a)*p }
func clamp01(p float64) float64    { return math.Max(0, math.Min(1, p)) }
func easeInOut(p float64) float64  { return p * p * (3 - 2*p) }
func easeIn(p float64) float64     { return p * p }
func easeOut(p float64) float64    { return 1 - (1-p)*(1-p) }
func easeOutBack(p float64) float64 {
	const c = 1.7
	p--
	return 1 + (c+1)*p*p*p + c*p*p
}

// pulse is a flash that starts at peak at t0 and fades out over d.
func pulse(t, t0, d, peak float64) float64 {
	if t < t0 || t > t0+d {
		return 0
	}
	return peak * (1 - (t-t0)/d)
}

// hash01 is a stable pseudo-random number in [0,1) for i and a salt.
func hash01(i, salt int) float64 {
	x := uint32(i)*0x9e3779b1 ^ uint32(salt)*0x85ebca77
	x ^= x >> 15
	x *= 0x2c1b3c6d
	x ^= x >> 12
	x *= 0x297a2d39
	x ^= x >> 15
	return float64(x%100000) / 100000
}

// figureAt is the bear at time t.
func (s stage) figureAt(t float64) figure {
	switch {
	case t < tLeanEnd:
		k := lerp(1, leanScale, easeOut(t/tLeanEnd))
		hx, hy := s.home()
		return s.fig(poseStand, 0, hx, hy, k)

	case t < tBackEnd:
		p := (t - tLeanEnd) / (tBackEnd - tLeanEnd)
		step := min(int(p*stepCount), stepCount-1)
		f := p*stepCount - float64(step)
		pe := (float64(step) + easeInOut(f)) / stepCount
		k := math.Exp(lerp(math.Log(leanScale), math.Log(s.kStand), pe))
		ax, ay := s.zoomAnchor(k)
		// Each step is a little hop, swaying side to side.
		hop := math.Sin(math.Pi * f)
		ay -= 110 * k * s.sy0 * hop
		side := 1.0
		if step%2 == 0 {
			side = -1
		}
		ax += side * 50 * k * s.sx0 * hop
		frame := 0
		if f > 0.12 && f < 0.88 {
			frame = 1 + step%2
		}
		return s.fig(poseStand, frame, ax, ay, k)

	case t < tLaunch:
		ax, ay := s.standing(s.kStand)
		c := easeInOut((t - tBackEnd) / (tLaunch - tBackEnd))
		return s.squash(s.fig(poseStand, 0, ax, ay, s.kStand), 1+0.08*c, 1-0.16*c)

	case t < tFlyEnd:
		ax, ay, k, _ := s.flight(t)
		return s.fig(poseFly, int(t/0.11)%2, ax, ay, k)

	case t < tLandEnd:
		ax, ay := s.standing(s.kStand)
		b := math.Sin(math.Pi * (t - tFlyEnd) / (tLandEnd - tFlyEnd))
		return s.squash(s.fig(poseStand, 0, ax, ay, s.kStand), 1+0.1*b, 1-0.18*b)

	case t < tCheerEnd:
		ax, ay := s.standing(s.kStand)
		f := s.fig(poseStand, 0, ax, ay, s.kStand)
		if t >= tShades {
			f.Frame = standCheer
			f.Return = true
			f.AY -= 90 * f.SY * math.Abs(math.Sin(2*math.Pi*(t-tShades)/(tCheerEnd-tShades)))
		}
		return f

	default:
		p := clamp01((t - tCheerEnd) / (celebTotal - tCheerEnd))
		k := math.Exp(lerp(math.Log(s.kStand), 0, easeIn(p)))
		ax, ay := s.zoomAnchor(k)
		f := s.fig(poseStand, 0, ax, ay, k)
		f.Return = true
		return f
	}
}

// flight returns the flying bear's anchor, scale and lap at time t. Lap 0
// leaves the middle and exits right; laps 1 and 2 cross the screen (near,
// then far); lap 3 comes in from the left and lands in the middle.
func (s stage) flight(t float64) (ax, ay, k float64, lap int) {
	ends := []float64{tLap0End, tLap1End, tLap2End, tFlyEnd}
	start := tLaunch
	for lap = 0; lap < 3 && t >= ends[lap]; lap++ {
		start = ends[lap]
	}
	g := clamp01((t - start) / (ends[lap] - start))
	h := s.h

	var cy float64
	switch lap {
	case 0:
		k = lerp(s.kStand, s.kMid, easeOut(g))
		cy = lerp(h/2, 0.3*h, easeIn(g))
	case 1:
		k = s.kMid * nearMul
		cy = 0.64*h + 0.05*h*math.Sin(2*math.Pi*1.5*g)
	case 2:
		k = s.kMid * farMul
		cy = 0.22*h + 0.04*h*math.Sin(2*math.Pi*2*g)
	default:
		k = lerp(s.kMid, s.kStand, easeInOut(g))
		cy = lerp(0.36*h, h/2, easeOut(g)) + 0.05*h*math.Sin(2*math.Pi*g)*(1-g)
	}

	offLeft := -flyRightX * k * s.sx0  // right edge just off the left side
	offRight := s.w - flyLeftX*k*s.sx0 // left edge just off the right side
	switch lap {
	case 0:
		ax = lerp(s.w/2, offRight, easeIn(g))
	case 3:
		ax = lerp(offLeft, s.w/2, easeOut(g))
	default:
		ax = lerp(offLeft, offRight, g)
	}
	// The vertical middle of the flying bear is at cy.
	ay = cy - flyCenterY*k*s.sy0
	return ax, ay, k, lap
}

// tail is where the top of the rainbow leaves the flying bear at time t,
// with the height of each band.
func (s stage) tail(t float64) (x, y, band float64, lap int) {
	ax, ay, k, lap := s.flight(t)
	return ax + rainbowX*k*s.sx0, ay + rainbowTop*k*s.sy0, rainbowBand * k * s.sy0, lap
}

// rainbow samples where the tail was over the last TrailSamples steps.
// Samples are clamped to the flight, so it grows out of the bear at takeoff,
// and it reels in over the last stretch before landing.
func (s stage) rainbow(t float64) []trailSegment {
	segs := make([]trailSegment, s.d.TrailSamples-1)
	if t <= tLaunch || t >= tFlyEnd {
		return segs
	}
	interval := s.d.TrailInterval * clamp01((tFlyEnd-t)/0.8)
	clampT := func(v float64) float64 { return math.Max(tLaunch, math.Min(tFlyEnd, v)) }
	wave := int(t / 0.15) // the bands step up and down, alternating

	prevT := clampT(t)
	px, py, pband, plap := s.tail(prevT)
	current := plap
	for i := range segs {
		st := clampT(t - float64(i+1)*interval)
		x, y, band, lap := s.tail(st)
		// Only this pass's rainbow (a pass at another distance would look
		// wrong), and nothing where the bear has barely moved.
		if lap == current && lap == plap && math.Hypot(x-px, y-py) >= 0.5 {
			y0 := py
			if (i+wave)%2 == 1 {
				y0 += pband / 4
			}
			segs[i] = trailSegment{
				Visible: true,
				X:       float32(math.Min(x, px)),
				Y:       float32(y0),
				W:       float32(math.Abs(x-px) + pband/2),
				Band:    float32(pband),
			}
		}
		prevT, px, py, pband, plap = st, x, y, band, lap
	}
	return segs
}

// starSpeed is how fast the starfield scrolls, from 0 (still) to 1: still
// while the bear stands, ramping up after launch and back down to land.
func starSpeed(t float64) float64 {
	const up, down = 0.5, 0.8
	switch {
	case t < tLaunch || t > tFlyEnd:
		return 0
	case t < tLaunch+up:
		return (t - tLaunch) / up
	case t > tFlyEnd-down:
		return (tFlyEnd - t) / down
	default:
		return 1
	}
}

// starScroll is how far the starfield has scrolled by t (the integral of
// starSpeed).
func starScroll(t float64) float64 {
	const up, down = 0.5, 0.8
	t = math.Min(t, tFlyEnd)
	if t <= tLaunch {
		return 0
	}
	if t < tLaunch+up {
		d := t - tLaunch
		return d * d / (2 * up)
	}
	sum := up / 2
	if t <= tFlyEnd-down {
		return sum + t - (tLaunch + up)
	}
	sum += tFlyEnd - down - (tLaunch + up)
	d := t - (tFlyEnd - down)
	return sum + d - d*d/(2*down)
}

func (s stage) stars(t float64) []particle {
	stars := make([]particle, s.d.StarsFar+s.d.StarsNear)
	scroll, speed := starScroll(t), starSpeed(t)
	for i := range stars {
		layer, size := 0.25, s.h/240
		if i >= s.d.StarsFar {
			layer, size = 0.6, s.h/160
		}
		x := math.Mod(hash01(i, 1)-scroll*layer, 1)
		if x < 0 {
			x++
		}
		twinkle := 1 + 0.5*math.Sin(2*math.Pi*(1.3*t+hash01(i, 3)))
		d := size * twinkle
		stars[i] = particle{
			Visible: true,
			X:       float32(x * s.w),
			Y:       float32(hash01(i, 2) * s.h),
			W:       float32(d + speed*layer*s.w*0.08), // streaks at speed
			H:       float32(d),
			Color:   colorWhite,
		}
	}
	return stars
}

func (s stage) sparkles(t float64) []particle {
	out := make([]particle, s.d.SparkleTrail+s.d.SparkleRing)

	// Along the rainbow.
	newest := int(math.Floor((t - tLaunch) / s.d.SparkleEvery))
	for j := 0; j < s.d.SparkleTrail; j++ {
		b := newest - j
		born := tLaunch + float64(b)*s.d.SparkleEvery
		age := t - born
		if b < 0 || born > tFlyEnd-0.3 || age < 0 || age > sparkleLife {
			continue
		}
		x, y, band, _ := s.tail(born)
		x += (hash01(b, 4) - 0.5) * band * 6
		y += (hash01(b, 5) - 0.2) * band * 6
		grow := 1 - math.Abs(2*age/sparkleLife-1)
		out[j] = particle{
			Visible: true,
			X:       float32(x), Y: float32(y),
			W:     float32(band * 2.2 * grow),
			H:     float32(math.Max(1, band*0.35*grow)),
			Color: colorWhite - b%2, // white and gold
		}
	}

	// A ring bursting out of the bear when the sunglasses go on.
	if age := t - tShades; age >= 0 && age <= 0.9 {
		f := s.figureAt(t)
		p := age / 0.9
		r := (0.5 + 1.3*easeOut(p)) * headRX
		grow := 1 - math.Abs(2*p-1)
		for j := 0; j < s.d.SparkleRing; j++ {
			a := 2 * math.Pi * float64(j) / float64(s.d.SparkleRing)
			arm := 0.06 * s.h * grow
			out[s.d.SparkleTrail+j] = particle{
				Visible: true,
				X:       float32(f.AX + math.Cos(a)*r*f.SX),
				Y:       float32(f.AY + math.Sin(a)*r*f.SY),
				W:       float32(arm),
				H:       float32(math.Max(1, arm*0.18)),
				Color:   colorGold + j%2,
			}
		}
	}
	return out
}

func (s stage) confetti(t float64) []particle {
	out := make([]particle, s.d.ConfettiLaunch+s.d.ConfettiShades)
	burst := func(from, n, salt int, born, speedMul float64) {
		age := t - born
		if age < 0 || age > confettiLife {
			return
		}
		f := s.figureAt(born + 0.001)
		for j := 0; j < n; j++ {
			i := from + j
			angle := lerp(-170, -10, hash01(i, salt)) * math.Pi / 180
			speed := lerp(0.5, 1.25, hash01(i, salt+1)) * s.h * speedMul
			vx, vy := math.Cos(angle)*speed, math.Sin(angle)*speed
			x := f.AX + vx*age
			y := f.AY + vy*age + 0.5*1.1*s.h*age*age
			size := s.h * lerp(0.012, 0.024, hash01(i, salt+2))
			flutter := 0.25 + 0.75*math.Abs(math.Cos(9*age+6*hash01(i, salt+3)))
			out[i] = particle{
				Visible: true,
				X:       float32(x), Y: float32(y),
				W:     float32(size * flutter),
				H:     float32(size * 0.6),
				Color: int(hash01(i, salt+4) * float64(len(partyColors))),
			}
		}
	}
	burst(0, s.d.ConfettiLaunch, 10, tLaunch, 1)
	burst(s.d.ConfettiLaunch, s.d.ConfettiShades, 20, tShades, 0.8)
	return out
}

// celebrationFrame describes everything on screen t seconds in.
func celebrationFrame(t float64, size fyne.Size, d detail) celebFrame {
	s := newStage(size, d)
	f := celebFrame{
		Figure:   s.figureAt(t),
		Trail:    s.rainbow(t),
		Stars:    s.stars(t),
		Sparkles: s.sparkles(t),
		Confetti: s.confetti(t),
	}
	f.Plate, f.PlateY = s.plate(t)
	f.Dust = s.dust(t)
	f.Subtitle = float32(clamp01((t-tPlateSlam-0.2)/0.3) * clamp01((tPlateLeave-t)/0.2))
	f.Flash = float32(math.Max(pulse(t, tLaunch, 0.3, 0.75),
		math.Max(pulse(t, tFlyEnd, 0.25, 0.4), pulse(t, tShades, 0.35, 0.85))))
	shake := pulse(t, tLaunch, 0.4, 0.025*s.h) + pulse(t, tFlyEnd, 0.25, 0.012*s.h) +
		pulse(t, tPlateSlam, 0.35, 0.03*s.h)
	f.ShakeX = float32(shake * math.Sin(t*90))
	f.ShakeY = float32(shake * math.Cos(t*77))
	return f
}

// celebArt is the generated bear art for one celebration, as mip chains.
type celebArt struct {
	head, ret []*image.RGBA
	stand     [standFrames][]*image.RGBA
	fly       [flyingFrames][]*image.RGBA
	plate     *image.RGBA
}

// celebration owns the overlay's canvas objects. Its methods run on the Fyne
// main thread, except the art preparation, which runs in the background.
type celebration struct {
	root *fyne.Container

	sky       *canvas.LinearGradient
	stars     []*canvas.Rectangle
	trail     [][6]*canvas.Rectangle
	sparkles  [][2]*canvas.Rectangle
	bodyLayer *fyne.Container
	headLayer *fyne.Container
	stand     [standFrames]*mipImage
	fly       [flyingFrames]*mipImage
	head, ret *mipImage
	confetti  []*canvas.Rectangle
	dust      []*canvas.Rectangle
	plate     *canvas.Image
	subtitle  *canvas.Text
	flash     *canvas.Rectangle

	playing  bool
	lastEnd  time.Time
	cooldown time.Duration
	settle   time.Duration // the pause on the reset face before starting
	now      func() time.Time
	// background runs prepare off the main thread, then the function it
	// returns on the main thread. Tests run both straight away.
	background func(prepare func() func())

	detail detail // fixed: the object pool is sized for it

	artMu    sync.Mutex
	artCache map[string][]*image.RGBA // generated mip chains by key
}

func newCelebration(d detail) *celebration {
	c := &celebration{
		detail:    d,
		root:      container.NewWithoutLayout(),
		sky:       canvas.NewVerticalGradient(skyTop, skyBottom),
		bodyLayer: container.NewWithoutLayout(),
		headLayer: container.NewWithoutLayout(),
		flash:     canvas.NewRectangle(color.NRGBA{R: 0xff, G: 0xff, B: 0xff}),
		cooldown:  celebCooldown,
		settle:    600 * time.Millisecond,
		now:       time.Now,
		artCache:  map[string][]*image.RGBA{},
		background: func(prepare func() func()) {
			go func() {
				start := prepare()
				fyne.Do(start)
			}()
		},
	}
	add := func(o fyne.CanvasObject) { c.root.Add(o) }

	add(c.sky)
	for i := 0; i < c.detail.StarsFar+c.detail.StarsNear; i++ {
		s := canvas.NewRectangle(partyColors[colorWhite])
		c.stars = append(c.stars, s)
		add(s)
	}
	for i := 0; i < c.detail.TrailSamples-1; i++ {
		var bands [6]*canvas.Rectangle
		for b := range bands {
			bands[b] = canvas.NewRectangle(rainbowColors[b])
			add(bands[b])
		}
		c.trail = append(c.trail, bands)
	}
	newSparkle := func() [2]*canvas.Rectangle {
		var arms [2]*canvas.Rectangle
		for a := range arms {
			arms[a] = canvas.NewRectangle(partyColors[colorWhite])
			add(arms[a])
		}
		return arms
	}
	for i := 0; i < c.detail.SparkleTrail; i++ {
		c.sparkles = append(c.sparkles, newSparkle())
	}
	add(c.bodyLayer)
	add(c.headLayer)
	for i := 0; i < c.detail.SparkleRing; i++ {
		c.sparkles = append(c.sparkles, newSparkle())
	}
	for i := 0; i < c.detail.ConfettiLaunch+c.detail.ConfettiShades; i++ {
		r := canvas.NewRectangle(partyColors[0])
		c.confetti = append(c.confetti, r)
		add(r)
	}
	for i := 0; i < c.detail.Dust; i++ {
		d := canvas.NewRectangle(dustColor)
		c.dust = append(c.dust, d)
		add(d)
	}
	// The plate's image is set when the art is ready.
	c.plate = canvas.NewImageFromImage(nil)
	c.plate.FillMode = canvas.ImageFillStretch
	c.plate.ScaleMode = canvas.ImageScaleSmooth // may be drawn below its resolution
	add(c.plate)
	c.subtitle = canvas.NewText("", color.White)
	c.subtitle.TextStyle = fyne.TextStyle{Bold: true, Monospace: true}
	c.subtitle.Alignment = fyne.TextAlignCenter
	add(c.subtitle)
	add(c.flash)

	for _, o := range c.root.Objects {
		if o != c.sky && o != c.bodyLayer && o != c.headLayer {
			o.Hide()
		}
	}
	c.root.Hide()
	return c
}

// Play starts the celebration for event. The bear leaves as depart and comes
// back as ret; onDone runs when the screen is back to normal, with ret
// filling it. Unless force is set, it won't start within the cooldown of the
// last one. It reports whether it's starting (the art is prepared in the
// background first, so it begins a moment later).
func (c *celebration) Play(depart, ret *Bear, event *entity.Event, force bool, onDone func()) bool {
	if c.playing {
		return false
	}
	if !force && !c.lastEnd.IsZero() && c.now().Sub(c.lastEnd) < c.cooldown {
		log.Debug("Celebration skipped: cooling down")
		return false
	}
	// The bear always sets off with a plain happy face: the caller puts it
	// on screen, and if the face was something else it holds for a beat
	// first so the change reads before the bear starts moving.
	settle := time.Duration(0)
	if depart == nil || depart.Name != closedMouthBear {
		settle = c.settle
	}
	depart = bears.GetBear(closedMouthBear)
	if ret == nil {
		ret = depart
	}
	c.playing = true
	size := c.size()
	subtitle := celebrationSubtitle(event)

	c.background(func() func() {
		began := time.Now()
		art, err := c.prepareArt(depart, ret, size)
		if wait := settle - time.Since(began); wait > 0 {
			time.Sleep(wait)
		}
		return func() {
			if err != nil {
				log.Error("Celebration: can't make the bear art", "err", err)
				c.playing = false
				return
			}
			c.start(art, subtitle, onDone)
		}
	})
	return true
}

func (c *celebration) size() fyne.Size {
	if s := c.root.Size(); !s.IsZero() {
		return s
	}
	return fyne.NewSize(width, height)
}

// load puts the art and subtitle into the overlay's objects.
func (c *celebration) load(art *celebArt, subtitle string) {
	c.head = newMipImage(art.head)
	c.ret = newMipImage(art.ret)
	c.headLayer.Objects = append(c.head.objects(), c.ret.objects()...)
	c.bodyLayer.Objects = nil
	for i := range art.stand {
		c.stand[i] = newMipImage(art.stand[i])
		c.bodyLayer.Objects = append(c.bodyLayer.Objects, c.stand[i].objects()...)
	}
	for i := range art.fly {
		c.fly[i] = newMipImage(art.fly[i])
		c.bodyLayer.Objects = append(c.bodyLayer.Objects, c.fly[i].objects()...)
	}
	c.plate.Image = art.plate
	c.plate.Refresh()
	c.subtitle.Text = subtitle
}

func (c *celebration) start(art *celebArt, subtitle string, onDone func()) {
	c.load(art, subtitle)
	c.root.Show()
	c.apply(0)

	// Count frames so the achieved frame rate can be checked on slow
	// hardware (it's logged at debug level).
	frames, began := 0, time.Now()
	a := fyne.NewAnimation(time.Duration(celebTotal*float64(time.Second)), func(p float32) {
		frames++
		c.apply(float64(p) * celebTotal)
		if p == 1 {
			if secs := time.Since(began).Seconds(); secs > 0 {
				fps := float64(frames) / secs
				log.Debug("Celebration finished", "frames", frames, "fps", fmt.Sprintf("%.1f", fps),
					"lite", c.detail == liteDetail, "objects", c.detail.objects())
				if fps < slowFPS && c.detail != liteDetail {
					log.Info("The victory celebration ran slowly; try -lite-animations", "fps", fmt.Sprintf("%.1f", fps))
				}
			}
			c.finish(onDone)
		}
	})
	a.Curve = fyne.AnimationLinear
	a.Start()
}

func (c *celebration) finish(onDone func()) {
	if !c.playing {
		return
	}
	c.playing = false
	c.lastEnd = c.now()
	c.root.Hide()
	// Drop the image objects (and so their textures); the art itself stays
	// cached for next time.
	c.headLayer.Objects = nil
	c.bodyLayer.Objects = nil
	c.head, c.ret = nil, nil
	c.plate.Image = nil
	c.plate.Refresh()
	c.stand = [standFrames]*mipImage{}
	c.fly = [flyingFrames]*mipImage{}
	if onDone != nil {
		onDone()
	}
}

// prepareArt generates (or fetches) the bear art for a screen size. It runs
// in the background.
func (c *celebration) prepareArt(depart, ret *Bear, size fyne.Size) (*celebArt, error) {
	s := newStage(size, c.detail)
	palFace, err := decodeBear(bears.GetBear(closedMouthBear))
	if err != nil {
		return nil, err
	}
	pal := samplePalette(palFace)

	// Heads at the screen's resolution at full size; bodies at the most
	// they're drawn at.
	qHead := math.Max(s.sx0, s.sy0)
	qStand := 0.6 * qHead
	qFly := s.kMid * nearMul * qHead * 1.1
	sizeKey := fmt.Sprintf("%.0fx%.0f", size.Width, size.Height)

	headFor := func(b *Bear) ([]*image.RGBA, error) {
		return c.cachedArt("head/"+b.File+"/"+sizeKey, func() (*image.RGBA, error) {
			face, err := decodeBear(b)
			if err != nil {
				return nil, err
			}
			if face.Bounds().Dx() != templateW || face.Bounds().Dy() != templateH {
				return nil, fmt.Errorf("%s isn't %dx%d", b.File, templateW, templateH)
			}
			return buildHead(face, pal, qHead), nil
		})
	}

	art := &celebArt{}
	if art.head, err = headFor(depart); err != nil {
		return nil, err
	}
	if art.ret, err = headFor(ret); err != nil {
		return nil, err
	}
	plate, err := c.cachedArt(fmt.Sprintf("plate/%s@%g", sizeKey, c.detail.PlateQ), func() (*image.RGBA, error) {
		return buildPlate(size, bannerText, c.detail.PlateQ)
	})
	if err != nil {
		return nil, err
	}
	art.plate = plate[0]
	for i := range art.stand {
		frame := i
		art.stand[i], _ = c.cachedArt(fmt.Sprintf("stand/%d/%s", i, sizeKey), func() (*image.RGBA, error) {
			return buildStanding(pal, frame, qStand), nil
		})
	}
	for i := range art.fly {
		frame := i
		art.fly[i], _ = c.cachedArt(fmt.Sprintf("fly/%d/%s", i, sizeKey), func() (*image.RGBA, error) {
			return buildFlying(pal, frame, qFly), nil
		})
	}
	return art, nil
}

func (c *celebration) cachedArt(key string, build func() (*image.RGBA, error)) ([]*image.RGBA, error) {
	c.artMu.Lock()
	chain, ok := c.artCache[key]
	c.artMu.Unlock()
	if ok {
		return chain, nil
	}
	img, err := build()
	if err != nil {
		return nil, err
	}
	chain = mipChain(img, 32)
	c.artMu.Lock()
	c.artCache[key] = chain
	c.artMu.Unlock()
	return chain, nil
}

func celebrationSubtitle(event *entity.Event) string {
	if event == nil {
		return ""
	}
	what := strings.TrimPrefix(event.Action, "Completed CTF task: ")
	if event.User == "" {
		return what
	}
	return event.User + " · " + what
}

// mipImage draws an image from whichever of its pre-shrunk copies is
// closest to (but not smaller than) the size it's drawn at. Fyne uploads an
// image's texture again every time it's resized, so this keeps each frame's
// upload small while the bear zooms.
type mipImage struct {
	levels []*canvas.Image // largest first
	shown  *canvas.Image
}

func newMipImage(chain []*image.RGBA) *mipImage {
	m := &mipImage{}
	for _, img := range chain {
		ci := canvas.NewImageFromImage(img)
		ci.FillMode = canvas.ImageFillStretch
		ci.ScaleMode = canvas.ImageScaleFastest // scaled on the GPU
		ci.Hide()
		m.levels = append(m.levels, ci)
	}
	return m
}

func (m *mipImage) objects() []fyne.CanvasObject {
	objs := make([]fyne.CanvasObject, len(m.levels))
	for i, l := range m.levels {
		objs[i] = l
	}
	return objs
}

func (m *mipImage) show(r rect) {
	if m == nil || len(m.levels) == 0 {
		return
	}
	pick := m.levels[0]
	for i := len(m.levels) - 1; i >= 0; i-- {
		if float32(m.levels[i].Image.Bounds().Dx()) >= r.W*0.9 {
			pick = m.levels[i]
			break
		}
	}
	if m.shown != pick {
		if m.shown != nil {
			m.shown.Hide()
		}
		m.shown = pick
		pick.Show()
	}
	place(pick, r)
}

func (m *mipImage) hide() {
	if m != nil && m.shown != nil {
		m.shown.Hide()
		m.shown = nil
	}
}

// apply puts the frame for time t on screen.
func (c *celebration) apply(t float64) {
	size := c.size()
	f := celebrationFrame(t, size, c.detail)
	full := rect{0, 0, size.Width, size.Height}
	for _, o := range []fyne.CanvasObject{c.sky, c.bodyLayer, c.headLayer} {
		place(o, full)
	}
	sx, sy := f.ShakeX, f.ShakeY
	shake := func(r rect) rect { return rect{r.X + sx, r.Y + sy, r.W, r.H} }

	for i, p := range f.Stars {
		setVisible(c.stars[i], p.Visible)
		place(c.stars[i], shake(rect{p.X, p.Y, p.W, p.H}))
	}

	for i, seg := range f.Trail {
		for b, band := range c.trail[i] {
			setVisible(band, seg.Visible)
			if seg.Visible {
				place(band, shake(rect{seg.X, seg.Y + float32(b)*seg.Band, seg.W, seg.Band + 0.5}))
			}
		}
	}

	for i, p := range f.Sparkles {
		arms := c.sparkles[i]
		for _, a := range arms {
			setVisible(a, p.Visible)
		}
		if p.Visible {
			for _, a := range arms {
				setColor(a, partyColors[p.Color])
			}
			place(arms[0], shake(rect{p.X - p.W/2, p.Y - p.H/2, p.W, p.H}))
			place(arms[1], shake(rect{p.X - p.H/2, p.Y - p.W/2, p.H, p.W}))
		}
	}

	// The bear: one body frame and one face at a time.
	fig := f.Figure
	for i, m := range c.stand {
		if fig.Pose == poseStand && fig.Frame == i {
			m.show(shake(fig.place(standArt)))
		} else {
			m.hide()
		}
	}
	for i, m := range c.fly {
		if fig.Pose == poseFly && fig.Frame == i {
			m.show(shake(fig.place(flyArt)))
		} else {
			m.hide()
		}
	}
	face, other := c.head, c.ret
	if fig.Return {
		face, other = c.ret, c.head
	}
	other.hide()
	face.show(shake(fig.place(headArt)))

	for i, p := range f.Confetti {
		setVisible(c.confetti[i], p.Visible)
		if p.Visible {
			setColor(c.confetti[i], partyColors[p.Color])
			place(c.confetti[i], shake(rect{p.X, p.Y, p.W, p.H}))
		}
	}

	for i, p := range f.Dust {
		setVisible(c.dust[i], p.Visible)
		if p.Visible {
			place(c.dust[i], shake(rect{p.X, p.Y, p.W, p.H}))
		}
	}

	// The banner plate. It isn't shaken: it's what's doing the shaking.
	pr := newStage(size, c.detail).plateRect()
	setVisible(c.plate, f.Plate)
	if f.Plate {
		place(c.plate, rect{pr.X, f.PlateY, pr.W, pr.H})
	}

	setVisible(c.subtitle, f.Subtitle > 0)
	if f.Subtitle > 0 {
		ts := size.Height / 22
		if c.subtitle.TextSize != ts {
			c.subtitle.TextSize = ts
			c.subtitle.Refresh()
		}
		setTextColor(c.subtitle, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: uint8(255 * quantize(f.Subtitle))})
		place(c.subtitle, rect{0, f.PlateY + pr.H + ts*0.1, size.Width, ts * 1.4})
	}

	setVisible(c.flash, f.Flash > 0)
	if f.Flash > 0 {
		setColor(c.flash, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: uint8(255 * quantize(f.Flash))})
		place(c.flash, full)
	}
}

// quantize rounds an opacity to 1/16ths so colors (and their cached text
// textures) don't change every frame.
func quantize(a float32) float32 { return float32(math.Round(float64(a)*16) / 16) }

// place moves and sizes obj. Unchanged values cost nothing.
func place(obj fyne.CanvasObject, r rect) {
	obj.Move(fyne.NewPos(r.X, r.Y))
	obj.Resize(fyne.NewSize(r.W, r.H))
}

func setVisible(obj fyne.CanvasObject, v bool) {
	if obj.Visible() == v {
		return
	}
	if v {
		obj.Show()
	} else {
		obj.Hide()
	}
}

func setColor(r *canvas.Rectangle, c color.Color) {
	if r.FillColor != c {
		r.FillColor = c
		r.Refresh()
	}
}

func setTextColor(t *canvas.Text, c color.Color) {
	if t.Color != c {
		t.Color = c
		t.Refresh()
	}
}
