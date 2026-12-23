//go:build !dot

package display

import (
	"image"
	"image/color"
	"math"
	"math/rand"
	"strings"
	"sync"
	"time"
)

// The bot face: the Face of the home screen and of the Face turn screen, after BBot
// (github.com/bwndapp/bbot, MIT): two round eyes under lids, and a mouth, on the front of a ball that
// turns to look. It has thirty moods (face_bot_moods.go), nine reactions that play over a mood and
// stack, a look that can be sent anywhere, and colors (themes). Everything it moves on is a spring,
// so one mood eases into the next and a reaction settles rather than stops.
//
// The numbers of the moods, the reactions, the spring constants and the geometry are BBot's, in its
// 100 by 100 units (the face is 100 wide); a unit here is a hundredth of the face's box.
//
// The original face of the Face turn screen (turn_face.go) is still there: face_mood "classic".

// What a mood is made of, in this order (face_bot_moods.go has the columns).
const (
	pLidT      = iota // 0..1, how far the top lid closes over the eye
	pLidB             // 0..1, the bottom lid
	pLidSkew          // 0..1, more top lid on the right eye only: the sceptical squint
	pScaleSkew        // the right eye's size against the left's
	pTilt             // degrees, the lids' slant: positive drops the inner edge (angry), negative the outer (sad)
	pEyeScale         // the eyes' size
	pSquashY          // their height on top of that
	pGap              // the distance between them
	pEyeY             // units, how high or low they sit
	pHead             // degrees, the head's tilt
	pGazeX            // -1..1, where the eyes rest, on top of where they are sent
	pGazeY
	pMouth // -1..1, the mouth's curve; positive smiles
	pOpen  // 0..1, how far it opens
	pTrack // how far the eyes follow where they are sent
	nParams
)

type botMood [nParams]float64

// BBot's own geometry, in units.
const (
	botHeadR   = 46.0
	botEyeX    = 19.0
	botEyeY    = -3.0
	botEyeR    = 12.0
	botTurn    = 0.36 // the furthest the ball turns, in radians
	botLean    = 1.8  // how far the head drifts toward where it looks
	botLidSlak = 1.0
	botMouthY  = 20.0
	botMouthW  = 14.0
	botTalkHld = 0.5 // seconds of quiet before a speaking mouth goes back to the mood's
	botStroke  = 3.2 // the mouth's line
)

// botTheme is the face's colors: the head and the lids (skin), the eyes and the mouth (ink) and a line
// round the head (ring). Without a disc there is no head at all, only the eyes and mouth on the page.
type botTheme struct {
	skin, ink, ring color.RGBA
	disc            bool
}

func botRGB(r, g, b uint8) color.RGBA { return color.RGBA{r, g, b, 255} }

var botThemes = map[string]botTheme{
	// bare: the eyes and mouth in warm white on whatever is behind, as the Face has always been.
	"bare":     {ink: botRGB(255, 250, 240)},
	"default":  {skin: botRGB(0, 0, 0), ink: botRGB(233, 235, 236), ring: botRGB(47, 51, 54), disc: true},
	"inverted": {skin: botRGB(244, 245, 246), ink: botRGB(16, 18, 20), ring: botRGB(205, 209, 212), disc: true},
	"acid":     {skin: botRGB(0, 0, 0), ink: botRGB(184, 255, 26), disc: true},
	"sky":      {skin: botRGB(0, 0, 0), ink: botRGB(76, 195, 255), disc: true},
	"amber":    {skin: botRGB(0, 0, 0), ink: botRGB(255, 180, 90), disc: true},
}

// botThemeOrder is the themes in the order the docs give them.
var botThemeOrder = []string{"bare", "default", "inverted", "acid", "sky", "amber"}

// botThemeFor is the theme called name, or "#rrggbb": that color of ink on a black head.
func botThemeFor(name string) (botTheme, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	if t, ok := botThemes[name]; ok {
		return t, true
	}
	if len(name) == 7 && name[0] == '#' {
		var c [3]uint8
		for i := range 3 {
			hi, ok1 := botNibble(name[1+2*i])
			lo, ok2 := botNibble(name[2+2*i])
			if !ok1 || !ok2 {
				return botTheme{}, false
			}
			c[i] = hi<<4 | lo
		}
		return botTheme{skin: botRGB(0, 0, 0), ink: botRGB(c[0], c[1], c[2]), disc: true}, true
	}
	return botTheme{}, false
}

func botNibble(b byte) (uint8, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	}
	return 0, false
}

// A spring: the value x chasing to, as BBot's are.
type botSpring struct{ x, v, to, k, d float64 }

func newBotSpring(v, k, d float64) botSpring { return botSpring{x: v, to: v, k: k, d: d} }

func (s *botSpring) advance(dt float64) {
	s.v += ((s.to-s.x)*s.k - s.v*s.d) * dt
	s.x += s.v * dt
}

func (s *botSpring) still() bool { return math.Abs(s.to-s.x) < 0.01 && math.Abs(s.v) < 0.1 }

func (s *botSpring) settle() { s.x, s.v = s.to, 0 }

// What the reactions add up to in a frame.
type botOff struct{ hx, hy, rot, sx, sy, blink, wink, winkL float64 }

type botReaction struct {
	dur   float64 // seconds
	apply func(p float64, o *botOff)
}

const botTau = 2 * math.Pi

func botEase(p float64) float64 {
	if p < 0.5 {
		return 2 * p * p
	}
	return 1 - 2*(1-p)*(1-p)
}

var botReactions = map[string]botReaction{
	"blink": {0.26, func(p float64, o *botOff) { o.blink = math.Max(o.blink, math.Pow(math.Sin(p*math.Pi), 0.55)) }},
	"wink":  {0.42, func(p float64, o *botOff) { o.wink = math.Max(o.wink, math.Pow(math.Sin(p*math.Pi), 0.55)) }},
	"nod":   {0.72, func(p float64, o *botOff) { o.hy += math.Sin(p*botTau*1.5) * 7 * (1 - p) }},
	"shake": {0.72, func(p float64, o *botOff) { o.hx += math.Sin(p*botTau*2) * 7 * (1 - p) }},
	"bounce": {0.85, func(p float64, o *botOff) {
		e := math.Sin(p*botTau) * (1 - p)
		o.hy -= math.Abs(e) * 13
		o.sy += e * 0.13
		o.sx -= e * 0.13
	}},
	"pop": {0.5, func(p float64, o *botOff) {
		e := math.Sin(p*math.Pi) * (1 - p*0.4)
		o.sx += e * 0.17
		o.sy += e * 0.17
	}},
	"boing": {0.95, func(p float64, o *botOff) {
		e := math.Sin(p*botTau*2.2) * math.Exp(-p*4)
		o.sy += e * 0.24
		o.sx -= e * 0.24
	}},
	"spin": {0.95, func(p float64, o *botOff) { o.rot += botEase(p) * 360 }},
	"jitter": {0.5, func(p float64, o *botOff) {
		d := 1 - p
		o.hx += math.Sin(p*79) * 2.2 * d
		o.hy += math.Cos(p*67) * 2.2 * d
	}},
}

// botReactionOrder is the reactions in BBot's order.
var botReactionOrder = []string{"blink", "wink", "nod", "shake", "bounce", "pop", "boing", "spin", "jitter"}

type botRun struct {
	r     botReaction
	start time.Time
}

// botFace is the face's whole state: what it has been told (mood, theme, look, reactions) and the
// springs and timers it moves on. Actions set it from other goroutines, the screen draws from it.
type botFace struct {
	mu sync.Mutex

	// Where the face was last drawn, and a finger on it (face_bot_touch.go).
	band, box         image.Rectangle
	tapN              int
	tapAt             time.Time
	touching, petting bool

	mood      string    // the mood Home Assistant chose, or "auto": the face's own (face_bot_auto.go)
	moodUntil time.Time // when it goes back to auto; zero for never
	theme     botTheme
	classic   bool // the Face turn screen's original face, not this one

	shape [nParams]botSpring
	gx    botSpring // where the eyes look
	gy    botSpring
	talk  botSpring // the voice being spoken, 0..1

	applied   string // the mood the springs are going to
	reacts    []botRun
	lookX     float64 // where the eyes were sent
	lookY     float64
	lookUntil time.Time
	wanderX   float64
	wanderY   float64
	wanderAt  time.Time
	blinkAt   time.Time

	started bool
	last    time.Time

	// The automatic layer (face_bot_auto.go): what it has been told of the device, and what it has
	// chosen to wear.
	prev                 botEvents
	seen                 bool
	tod                  string // the time of day's mood: sleepy before the night, asleep in it
	lingerMood, lingerRx string // the mood and reaction for the answer just given
	evMood               string // a mood for an event, until evUntil
	evUntil              time.Time
	idleMood             string // a mood of its own, now and then, until idleUntil
	idleUntil, nextIdle  time.Time

	// The speaking mouth, smoothed by hand rather than by a spring: fast to open, slow to close.
	mOpen, mVis, mMode, mSilent float64

	// What the last step worked out, for drawing.
	off                botOff
	lean               float64 // the head's jiggle with the voice
	jig                float64
	swell              float64
	shut               float64
	speak, gxv, gyv    float64
	phaseKey           string
	nowMs              float64
	headT              [2]float64
	headRot, tsx, tsy  float64
	wideScale, roundSc float64
}

var bot = newBot()

func newBot() *botFace {
	b := &botFace{mood: "auto", theme: botThemes["bare"], applied: "idle"}
	for i := range b.shape {
		b.shape[i] = newBotSpring(botMoods["idle"][i], 190, 24)
	}
	b.gx, b.gy = newBotSpring(0, 150, 19), newBotSpring(0, 150, 19)
	b.talk = newBotSpring(0, 950, 22)
	return b
}

// botSetMood puts the mood on, for seconds if that is above zero, else until another.
func (b *botFace) setMood(name string, seconds float64, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		name = "auto"
	}
	if name == "classic" {
		b.classic = true
		b.mood, b.moodUntil = "auto", time.Time{}
		return true
	}
	if name == "auto" {
		b.classic = false
		b.mood, b.moodUntil = "auto", time.Time{}
		return true
	}
	if _, ok := botMoods[name]; !ok {
		return false
	}
	b.classic = false
	b.mood, b.moodUntil = name, time.Time{}
	if seconds > 0 {
		b.moodUntil = now.Add(time.Duration(seconds * float64(time.Second)))
	}
	return true
}

func (b *botFace) setTheme(name string) bool {
	t, ok := botThemeFor(name)
	if !ok {
		return false
	}
	b.mu.Lock()
	b.theme = t
	b.mu.Unlock()
	return true
}

// react plays the reactions named, which stack.
func (b *botFace) react(names []string, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	var runs []botRun
	for _, n := range names {
		r, ok := botReactions[strings.ToLower(n)]
		if !ok {
			return false
		}
		runs = append(runs, botRun{r, now})
	}
	b.reacts = append(b.reacts, runs...)
	return true
}

// look sends the eyes to x, y (-1 to 1 from straight ahead) for seconds.
func (b *botFace) look(x, y, seconds float64, now time.Time) {
	b.mu.Lock()
	b.lookX, b.lookY = botClamp(x, -1, 1), botClamp(y, -1, 1)
	if seconds <= 0 {
		seconds = 0.9
	}
	b.lookUntil = now.Add(time.Duration(seconds * float64(time.Second)))
	b.mu.Unlock()
}

func (b *botFace) isClassic() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.classic
}

func (b *botFace) hasDisc() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.theme.disc
}

func botClamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func botRand(a, b float64) float64 { return a + rand.Float64()*(b-a) }

// moodFor is the mood the face wears in phase: its own for a turn, what it has been told (face_mood)
// otherwise, and when it has been told nothing, what it chooses: the mood of an event just past, the
// time of day's, a mood of its own now and then, or idle.
func (b *botFace) moodFor(phase string, now time.Time) string {
	switch phase {
	case "listening":
		return "curious"
	case "thinking":
		return "thinking"
	case "lingering":
		if b.lingerMood != "" {
			return b.lingerMood
		}
		return "happy"
	}
	if !b.moodUntil.IsZero() && now.After(b.moodUntil) {
		b.mood, b.moodUntil = "auto", time.Time{}
	}
	if b.mood != "auto" {
		return b.mood
	}
	switch {
	case b.evMood != "" && now.Before(b.evUntil):
		return b.evMood
	case b.tod != "":
		return b.tod
	case b.idleMood != "" && now.Before(b.idleUntil):
		return b.idleMood
	}
	return "idle"
}

// step moves the face on to now: the springs, the blinks, the wandering look, the reactions and the
// speaking mouth. level is the voice being spoken, 0 to 1; listen what is being heard, for the eyes to
// swell with. A frame drawn twice at the same time is stepped once.
func (b *botFace) step(now time.Time, phase string, level, listen float64) {
	if !b.started {
		b.started, b.last = true, now
		b.blinkAt = now.Add(time.Duration(botRand(1.2, 4.2) * float64(time.Second)))
		b.wanderAt = now
		b.nextIdle = now.Add(time.Duration(botRand(20, 60) * float64(time.Second)))
		for i := range b.shape {
			b.shape[i].to = botMoods[b.moodFor(phase, now)][i]
			b.shape[i].settle()
		}
		b.applied = b.moodFor(phase, now)
	}
	dt := now.Sub(b.last).Seconds()
	if dt < 0 {
		dt = 0
	}
	b.last = now
	dt = math.Min(dt, 0.25)

	if b.mood == "auto" && phase == idlePhase && b.tod == "" && !now.Before(b.nextIdle) {
		b.pickIdle(now)
	}
	if m := b.moodFor(phase, now); m != b.applied {
		for i := range b.shape {
			b.shape[i].to = botMoods[m][i]
		}
		b.applied = m
	}

	// A turn's last word (lingering) holds still: no blink, no new look, so the face can settle and
	// the screen stop drawing it.
	still := phase == "lingering"
	// Where the eyes want to be: sent somewhere, or wandering slowly, on a clock.
	var tx, ty float64
	if now.Before(b.lookUntil) {
		tx, ty = b.lookX, b.lookY
	} else {
		if now.After(b.wanderAt) && !still {
			b.wanderAt = now.Add(time.Duration(botRand(1.2, 4.5) * float64(time.Second)))
			if rand.Float64() < 0.3 {
				b.wanderX, b.wanderY = 0, 0
			} else {
				b.wanderX, b.wanderY = botRand(-0.7, 0.7), botRand(-0.45, 0.45)
			}
		}
		tx, ty = b.wanderX, b.wanderY
	}
	track := b.shape[pTrack].x
	b.gx.to = botClamp(tx*track+b.shape[pGazeX].x, -1.15, 1.15)
	b.gy.to = botClamp(ty*track+b.shape[pGazeY].x, -1.15, 1.15)
	b.talk.to = botClamp(level, 0, 1)

	if dt > 0 {
		n := int(math.Ceil(dt * 120))
		h := dt / float64(n)
		for range n {
			for i := range b.shape {
				b.shape[i].advance(h)
			}
			b.gx.advance(h)
			b.gy.advance(h)
			b.talk.advance(h)
		}
		for i := range b.shape {
			if b.shape[i].still() {
				b.shape[i].settle()
			}
		}
		if b.gx.still() {
			b.gx.settle()
		}
		if b.gy.still() {
			b.gy.settle()
		}
		if b.talk.still() && b.talk.to == 0 {
			b.talk.settle()
		}
	}

	// The involuntary blink, now and then a double. Eyes the mood holds shut do not blink.
	if now.After(b.blinkAt) && !still {
		if b.shape[pLidT].to+b.shape[pLidB].to < 0.9 {
			b.reacts = append(b.reacts, botRun{botReactions["blink"], now})
		}
		if rand.Float64() < 0.24 {
			b.blinkAt = now.Add(240 * time.Millisecond)
		} else {
			b.blinkAt = now.Add(time.Duration(botRand(2.2, 6.0) * float64(time.Second)))
		}
	}

	o := botOff{sx: 1, sy: 1}
	live := b.reacts[:0]
	for _, r := range b.reacts {
		p := now.Sub(r.start).Seconds() / r.r.dur
		if p >= 1 {
			continue
		}
		if p > 0 {
			r.r.apply(p, &o)
		}
		live = append(live, r)
	}
	b.reacts = live
	b.off = o

	// The speaking mouth.
	t := botClamp(b.talk.x, 0, 1)
	rate := func(r float64) float64 { return 1 - math.Pow(1-r, math.Min(dt, 0.1)*60) }
	target := t * 0.9
	if target > b.mOpen {
		b.mOpen += (target - b.mOpen) * rate(0.5)
	} else {
		b.mOpen += (target - b.mOpen) * rate(0.22)
	}
	sounding := t > 0.03 || b.mOpen > 0.05
	vis := 0.0
	if sounding {
		vis = 1
	}
	if sounding {
		b.mVis += (vis - b.mVis) * rate(0.28)
		b.mSilent = 0
	} else {
		b.mVis += (vis - b.mVis) * rate(0.1)
		b.mSilent += dt
	}
	speaking := 0.0
	if b.mSilent < botTalkHld {
		speaking = 1
	}
	if speaking > b.mMode {
		b.mMode += (speaking - b.mMode) * rate(1)
	} else {
		b.mMode += (speaking - b.mMode) * rate(0.06)
	}
	if !sounding && b.mSilent > 2 {
		b.mOpen, b.mVis, b.mMode = 0, 0, 0
	}

	b.speak = t
	b.swell = 1 + 0.14*botClamp(listen, 0, 1)
	b.phaseKey = phase
}

// busy is whether the face is moving or about to: a frame soon is needed.
func (b *botFace) busy(now time.Time, phase string) bool {
	if len(b.reacts) > 0 || now.Before(b.lookUntil) || b.moodFor(phase, now) != b.applied {
		return true
	}
	for i := range b.shape {
		if !b.shape[i].still() || b.shape[i].x != b.shape[i].to {
			return true
		}
	}
	return !b.gx.still() || b.gx.x != b.gx.to || !b.gy.still() || b.gy.x != b.gy.to ||
		b.talk.x != 0 || b.mVis > 0.002 || b.mMode > 0.002
}

// settled is whether the face has stopped for a turn in phase: no frames are needed for it.
func (b *botFace) settled(phase string, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return !b.busy(now, phase)
}

// wait is how long the face at rest can stay as drawn at now: a frame soon while it moves, else until
// the next thing it does or the next second, for the time under it.
func (b *botFace) wait(now time.Time) time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.started || b.busy(now, idlePhase) {
		return idleFrameFast
	}
	wait := now.Truncate(time.Second).Add(time.Second).Sub(now)
	// A blink or a glance that is due is drawn at once; a mood's end only if it is still to come.
	wait = min(wait, b.blinkAt.Sub(now), b.wanderAt.Sub(now))
	for _, at := range []time.Time{b.moodUntil, b.evUntil, b.idleUntil, b.nextIdle} {
		if at.After(now) {
			wait = min(wait, at.Sub(now))
		}
	}
	return max(wait, idleFrameFast)
}

// A 2 by 2 matrix, row by row, and what is done with it.
type botM2 [4]float64

func (a botM2) mul(b botM2) botM2 {
	return botM2{a[0]*b[0] + a[1]*b[2], a[0]*b[1] + a[1]*b[3], a[2]*b[0] + a[3]*b[2], a[2]*b[1] + a[3]*b[3]}
}

func (a botM2) apply(x, y float64) (float64, float64) { return a[0]*x + a[1]*y, a[2]*x + a[3]*y }

func (a botM2) inv() botM2 {
	d := a[0]*a[3] - a[1]*a[2]
	if math.Abs(d) < 1e-9 {
		d = 1e-9
	}
	return botM2{a[3] / d, -a[1] / d, -a[2] / d, a[0] / d}
}

func botRot(a float64) botM2 {
	s, c := math.Sincos(a)
	return botM2{c, -s, s, c}
}

func botScale(x, y float64) botM2 { return botM2{x, 0, 0, y} }

// botProject lifts a point of the flat face onto the front of the ball, turns it by yaw and pitch and
// drops it back: where it lands, how much a circle there is squashed across the way it moved, and the
// way it moved.
func botProject(px, py, cy, sy, cp, sp float64) (x, y, squash, phi float64) {
	pz := math.Sqrt(math.Max(botHeadR*botHeadR-px*px-py*py, 1))
	x1 := px*cy + pz*sy
	z1 := pz*cy - px*sy
	y = py*cp - z1*sp
	z2 := py*sp + z1*cp
	return x1, y, botClamp(z2/pz, 0.25, 1), math.Atan2(y, x1)
}

// botSegDist is how far x, y is from the segment a to b.
func botSegDist(x, y float64, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	l := dx*dx + dy*dy
	t := 0.0
	if l > 0 {
		t = botClamp(((x-a[0])*dx+(y-a[1])*dy)/l, 0, 1)
	}
	return math.Hypot(x-(a[0]+t*dx), y-(a[1]+t*dy))
}

// botLineDist is how far x, y is from a line through pts.
func botLineDist(pts [][2]float64, x, y float64) float64 {
	d := math.Inf(1)
	for i := 1; i < len(pts); i++ {
		d = min(d, botSegDist(x, y, pts[i-1], pts[i]))
	}
	return d
}

// botPolyDist is how far x, y is from the edge of the shape pts close, negative inside.
func botPolyDist(pts [][2]float64, x, y float64) float64 {
	in := false
	d := math.Inf(1)
	j := len(pts) - 1
	for i := range pts {
		a, b := pts[j], pts[i]
		if (a[1] > y) != (b[1] > y) && x < (b[0]-a[0])*(y-a[1])/(b[1]-a[1])+a[0] {
			in = !in
		}
		d = min(d, botSegDist(x, y, a, b))
		j = i
	}
	if in {
		return -d
	}
	return d
}

// quad adds n points along the curve from p0 by the control c to p1, not the first.
func botQuad(pts [][2]float64, p0, c, p1 [2]float64, n int) [][2]float64 {
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		u := 1 - t
		pts = append(pts, [2]float64{u*u*p0[0] + 2*u*t*c[0] + t*t*p1[0], u*u*p0[1] + 2*u*t*c[1] + t*t*p1[1]})
	}
	return pts
}

func botBounds(pts [][2]float64, pad float64) image.Rectangle {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range pts {
		x0, y0, x1, y1 = min(x0, p[0]), min(y0, p[1]), max(x1, p[0]), max(y1, p[1])
	}
	return image.Rect(int(math.Floor(x0-pad)), int(math.Floor(y0-pad)), int(math.Ceil(x1+pad)), int(math.Ceil(y1+pad)))
}

// botPaint lays col over b by dist, the distance from the edge of the shape in pixels, negative inside.
func botPaint(dst *image.RGBA, b image.Rectangle, col color.RGBA, alpha float64, dist func(x, y float64) float64) {
	b = b.Intersect(dst.Rect)
	if alpha <= 0.003 {
		return
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if a := clamp01(0.5-dist(float64(x)+0.5, float64(y)+0.5)) * alpha; a > 0 {
				turnPut(dst, x, y, col, a)
			}
		}
	}
}

// botBox is the square the face is drawn in for band: for a disc a little smaller than the band, to
// leave room for a bounce or a pop to swell it, or for no disc one a half taller than the band, since
// the eyes and mouth only fill the middle of it.
func botBox(band image.Rectangle, disc bool) image.Rectangle {
	cx, cy := (band.Min.X+band.Max.X)/2, (band.Min.Y+band.Max.Y)/2
	half := min(band.Dx(), band.Dy()) * 42 / 100
	if !disc {
		half = min(band.Dy()*3/2, band.Dx()) / 2
	}
	return image.Rect(cx-half, cy-half, cx+half, cy+half)
}

// render steps the face to now and draws it in band, over ground, for the turn in v.
func (b *botFace) render(dst *image.RGBA, band image.Rectangle, v *eqView, now time.Time, ground color.RGBA) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var level, listen float64
	if len(v.level) > 0 {
		e := turnEnergy(v)
		switch v.phase {
		case "replying":
			level = e
		case "listening":
			listen = e
		}
	}
	b.step(now, v.phase, level, listen)

	th := b.theme
	if !th.disc && luma(ground.R, ground.G, ground.B) > 128 {
		th.ink = mix(ground, botRGB(0, 0, 0), 0.85)
	}
	box := botBox(band, th.disc)
	b.band, b.box = band, box // where a finger is on the face (face_bot_touch.go)
	u := float64(min(box.Dx(), box.Dy()))
	s := u / 100
	cx, cy := float64(box.Min.X+box.Max.X)/2, float64(box.Min.Y+box.Max.Y)/2
	ms := float64(now.UnixMilli() % (1 << 40))

	o, talk := b.off, b.speak
	gx, gy := b.gx.x, b.gy.x
	// The head: drifts a little toward what it looks at, and jiggles with a voice.
	hx := o.hx + gx*botLean
	hy := o.hy + gy*botLean - talk*(1+math.Sin(ms*0.013)*0.9)
	rot := (o.rot + b.shape[pHead].x + math.Sin(ms*0.021)*talk*1.7) * math.Pi / 180
	tsx := o.sx * (1 - talk*0.012)
	tsy := o.sy * (1 + talk*0.028)
	H := botRot(rot).mul(botScale(tsx, tsy))
	// toScreen is a point of the head, in units, on the screen.
	toScreen := func(x, y float64) (float64, float64) {
		x, y = H.apply(x, y)
		return cx + s*(hx+x), cy + s*(hy+y)
	}

	// The head, if it has one.
	if th.disc {
		b.drawDisc(dst, th, H, cx+s*hx, cy+s*hy, s)
	}

	yaw, pitch := gx*botTurn, -gy*botTurn
	cyw, syw := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)

	scale := b.shape[pEyeScale].x * b.swell
	for _, side := range []float64{-1, 1} {
		shut := o.blink
		if side > 0 {
			shut = math.Max(o.blink, o.wink)
		} else {
			shut = math.Max(o.blink, o.winkL)
		}
		lidTop := botClamp(b.shape[pLidT].x+max(0, side)*b.shape[pLidSkew].x, 0, 1)
		lidBot := botClamp(b.shape[pLidB].x, 0, 1)
		skewed := scale
		if side > 0 {
			skewed *= 1 + b.shape[pScaleSkew].x
		}
		sx := skewed
		sy := math.Max(skewed*b.shape[pSquashY].x*(1-shut*0.94), 0.001)

		px, py, sq, phi := botProject(side*botEyeX*b.shape[pGap].x, botEyeY+b.shape[pEyeY].x, cyw, syw, cp, sp)
		A := botRot(phi).mul(botScale(sq, 1)).mul(botRot(-phi)).mul(botScale(sx, sy))
		ox, oy := toScreen(px, py)
		M := botM2{H[0]*A[0] + H[1]*A[2], H[0]*A[1] + H[1]*A[3], H[2]*A[0] + H[3]*A[2], H[2]*A[1] + H[3]*A[3]}
		for i := range M {
			M[i] *= s
		}
		J := M.inv()
		spin := -side * b.shape[pTilt].x * math.Pi / 180
		ss, cs := math.Sincos(spin)
		span := 2*botEyeR + botLidSlak
		ty := -botEyeR + lidTop*span
		by := botEyeR - lidBot*span

		ex := (math.Abs(M[0]) + math.Abs(M[1])) * (botEyeR + 1)
		ey := (math.Abs(M[2]) + math.Abs(M[3])) * (botEyeR + 1)
		box := image.Rect(int(ox-ex)-1, int(oy-ey)-1, int(ox+ex)+2, int(oy+ey)+2)
		botPaint(dst, box, th.ink, 1, func(x, y float64) float64 {
			dx, dy := x-ox, y-oy
			qx, qy := J[0]*dx+J[1]*dy, J[2]*dx+J[3]*dy
			// The eye, and the two lids, each as a distance (positive outside) and which way it grows.
			r := math.Hypot(qx, qy)
			d, gxl, gyl := r-botEyeR, 0.0, 1.0
			if r > 1e-9 {
				gxl, gyl = qx/r, qy/r
			}
			// In the lids' frame, rotated by the tilt.
			qpy := -qx*ss + qy*cs
			if dt := ty - qpy; dt > d {
				d, gxl, gyl = dt, ss, -cs
			}
			if db := qpy - by; db > d {
				d, gxl, gyl = db, -ss, cs
			}
			// The distance in pixels: how fast it grows across the screen.
			return d / math.Max(math.Hypot(J[0]*gxl+J[2]*gyl, J[1]*gxl+J[3]*gyl), 1e-6)
		})
	}

	b.drawMouth(dst, th, cyw, syw, cp, sp, H, toScreen, s)
	b.shut = 0
}

// drawDisc draws the head: a ball turned into an ellipse by the head's own turn and squash, with its ring.
func (b *botFace) drawDisc(dst *image.RGBA, th botTheme, H botM2, cx, cy, s float64) {
	M := botM2{H[0] * s, H[1] * s, H[2] * s, H[3] * s}
	J := M.inv()
	ex := (math.Abs(M[0]) + math.Abs(M[1])) * botHeadR
	ey := (math.Abs(M[2]) + math.Abs(M[3])) * botHeadR
	r := image.Rect(int(cx-ex)-2, int(cy-ey)-2, int(cx+ex)+3, int(cy+ey)+3).Intersect(dst.Rect)
	// How far, in the head's own units, one pixel is, at the least: the edge band is a pixel or two.
	smin := math.Min(math.Hypot(M[0], M[2]), math.Hypot(M[1], M[3]))
	band := 2 / math.Max(smin, 1e-6)
	inner := (botHeadR - band) * (botHeadR - band)
	outer := (botHeadR + band) * (botHeadR + band)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			qx, qy := J[0]*dx+J[1]*dy, J[2]*dx+J[3]*dy
			r2 := qx*qx + qy*qy
			if r2 < inner {
				i := dst.PixOffset(x, y)
				p := dst.Pix[i : i+4 : i+4]
				p[0], p[1], p[2], p[3] = th.skin.R, th.skin.G, th.skin.B, 255
				continue
			}
			if r2 > outer {
				continue
			}
			rr := math.Sqrt(r2)
			gxl, gyl := qx/rr, qy/rr
			d := (rr - botHeadR) / math.Max(math.Hypot(J[0]*gxl+J[2]*gyl, J[1]*gxl+J[3]*gyl), 1e-6)
			turnPut(dst, x, y, th.skin, clamp01(0.5-d))
			if th.ring != (color.RGBA{}) {
				turnPut(dst, x, y, th.ring, clamp01(0.5-(math.Abs(d)-0.5)))
			}
		}
	}
}

// drawMouth draws the mouth on the ball under the eyes: the mood's line, or its open shape, or the
// shape of a voice being spoken.
func (b *botFace) drawMouth(dst *image.RGBA, th botTheme, cyw, syw, cp, sp float64, H botM2, toScreen func(x, y float64) (float64, float64), s float64) {
	mx, my, sq, phi := botProject(0, botMouthY, cyw, syw, cp, sp)
	A := botRot(phi).mul(botScale(sq, 1)).mul(botRot(-phi))
	// at is a point of the mouth, in its own units, on the screen.
	at := func(x, y float64) [2]float64 {
		ax, ay := A.apply(x, y)
		sx, sy := toScreen(mx+ax, my+ay)
		return [2]float64{sx, sy}
	}
	open := botClamp(b.shape[pOpen].x, 0, 1)
	curve := b.shape[pMouth].x
	line := s * botStroke / 2 * (math.Abs(H[0]) + math.Abs(H[3])) / 2 * 1.0

	// The mood's mouth: gone by the time it is a share open, and gone while a voice is.
	if a := botClamp(1-open*2.5, 0, 1) * (1 - b.mMode); a > 0.01 {
		w := botMouthW
		cw := math.Max(0.5, w*(1-open*1.6))
		var pts [][2]float64
		p0, p1 := [2]float64{-cw, 0}, [2]float64{cw, 0}
		pts = append(pts, at(p0[0], p0[1]))
		raw := botQuad(nil, p0, [2]float64{0, curve * 11}, p1, 10)
		for _, p := range raw {
			pts = append(pts, at(p[0], p[1]))
		}
		botPaint(dst, botBounds(pts, line+2), th.ink, a, func(x, y float64) float64 { return botLineDist(pts, x, y) - line })
	}
	if ry := open * 9.5; ry > 0.3 && b.mMode < 0.999 {
		rx := 6.5 + open*3.2
		var pts [][2]float64
		for i := range 28 {
			a := botTau * float64(i) / 28
			pts = append(pts, at(rx*math.Cos(a), 2+ry*math.Sin(a)))
		}
		botPaint(dst, botBounds(pts, 2), th.ink, 1-b.mMode, func(x, y float64) float64 { return botPolyDist(pts, x, y) })
	}
	if b.mVis >= 0.002 {
		mw := 11.5 - b.mOpen*3.2
		md := 1.6 + b.mOpen*15
		tc := 1.6
		p0, p1 := [2]float64{-mw, 0}, [2]float64{mw, 0}
		raw := [][2]float64{p0}
		raw = botQuad(raw, p0, [2]float64{0, tc}, p1, 8)
		raw = botQuad(raw, p1, [2]float64{mw, md}, [2]float64{0, md}, 8)
		raw = botQuad(raw, [2]float64{0, md}, [2]float64{-mw, md}, p0, 8)
		pts := make([][2]float64, 0, len(raw))
		for _, p := range raw {
			pts = append(pts, at(p[0], p[1]))
		}
		botPaint(dst, botBounds(pts, 2), th.ink, b.mVis, func(x, y float64) float64 { return botPolyDist(pts, x, y) })
	}
}
