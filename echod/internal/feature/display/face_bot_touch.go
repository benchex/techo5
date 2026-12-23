//go:build !dot

package display

import (
	"image"
	"math"
	"math/rand"
	"time"
)

// A finger on the face: the eyes follow it, a tap on an eye or the mouth does what it says, taps in a
// row annoy it, and a finger held on it pets it. The device's own touch handling is
// face_touch_show.go; this is what the face does with where and how it was touched.

// botTouchReactions are reactions only a touch starts, so they are not in BBot's nine.
var botTouchReactions = map[string]botReaction{
	// winkl is the left eye shut, as wink is the right.
	"winkl": {0.42, func(p float64, o *botOff) { o.winkL = math.Max(o.winkL, math.Pow(math.Sin(p*math.Pi), 0.55)) }},
}

const (
	// botTapGap is the longest pause between taps that still count as a row of them.
	botTapGap = 1600 * time.Millisecond
	// botAnnoyedAt and botAngryAt are the taps in a row after which it is annoyed, and angry.
	botAnnoyedAt, botAngryAt = 3, 5
	// botPetFor is how long it stays pleased after a finger held on it is lifted.
	botPetFor = 2500 * time.Millisecond
)

// inFace is whether a screen point is in the part of the screen the face was last drawn in.
func (b *botFace) inFace(x, y int) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return !b.band.Empty() && image.Pt(x, y).In(b.band)
}

// partAt is what is at a screen point: "eyeL", "eyeR", "mouth" or "head" (anything else on the face).
// The eyes are named as the viewer sees them. b.mu is held.
func (b *botFace) partAt(x, y int) string {
	u := float64(min(b.box.Dx(), b.box.Dy())) / 100
	if u <= 0 {
		return "head"
	}
	cx, cy := float64(b.box.Min.X+b.box.Max.X)/2, float64(b.box.Min.Y+b.box.Max.Y)/2
	dx, dy := (float64(x)-cx)/u, (float64(y)-cy)/u
	switch {
	case math.Hypot(dx+botEyeX, dy-botEyeY) < 17:
		return "eyeL"
	case math.Hypot(dx-botEyeX, dy-botEyeY) < 17:
		return "eyeR"
	case math.Abs(dx) < 24 && dy > botMouthY-12 && dy < botMouthY+14:
		return "mouth"
	}
	return "head"
}

// lookAt turns the eyes to a screen point: the middle of the face is straight ahead, its edge all the
// way round. b.mu is held.
func (b *botFace) lookAt(x, y int, seconds float64, now time.Time) {
	if b.band.Empty() {
		return
	}
	hw, hh := float64(b.band.Dx())/2, float64(b.band.Dy())/2
	cx, cy := float64(b.band.Min.X)+hw, float64(b.band.Min.Y)+hh
	b.lookX, b.lookY = botClamp((float64(x)-cx)/hw, -1, 1), botClamp((float64(y)-cy)/hh, -1, 1)
	b.lookUntil = now.Add(time.Duration(seconds * float64(time.Second)))
}

// touchDown is a finger landing at a point; it reports whether the face has it. The eyes look at it.
func (b *botFace) touchDown(x, y int, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.band.Empty() || !image.Pt(x, y).In(b.band) {
		return false
	}
	b.touching = true
	b.lookAt(x, y, 0.8, now)
	return true
}

// touchMove is the finger that came down on the face moving to a point.
func (b *botFace) touchMove(x, y int, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.touching {
		b.lookAt(x, y, 0.8, now)
	}
}

// touchUp is the finger lifting; it keeps the eyes where they were for a moment.
func (b *botFace) touchUp(now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.touching = false
	if b.petting {
		b.petting = false
		b.evUntil = now.Add(botPetFor)
	}
}

// fingerOnFace is whether a finger that came down on the face is still down.
func (b *botFace) fingerOnFace() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.touching || b.petting
}

// touchTap is a tap at a point of the face. Taps in a row annoy it, then anger it; otherwise what it
// does depends on what was tapped.
func (b *botFace) touchTap(x, y int, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if now.Sub(b.tapAt) > botTapGap {
		b.tapN = 0
	}
	b.tapN++
	b.tapAt = now
	b.lookAt(x, y, 0.8, now)
	switch {
	case b.tapN >= botAngryAt:
		b.event("angry", 8, "jitter", now)
		return
	case b.tapN >= botAnnoyedAt:
		b.event("annoyed", 6, "shake", now)
		return
	}
	switch b.partAt(x, y) {
	case "eyeL":
		b.push("winkl", now)
	case "eyeR":
		b.push("wink", now)
	case "mouth":
		if rand.Intn(2) == 0 {
			b.event("joy", 2.5, "boing", now)
		} else {
			b.event("surprised", 2, "pop", now)
		}
	default:
		b.push([]string{"pop", "boing", "bounce", "nod"}[rand.Intn(4)], now)
	}
}

// touchHold is a finger held on the face: it is pleased for as long as the finger stays.
func (b *botFace) touchHold(x, y int, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.petting = true
	b.lookAt(x, y, 0.8, now)
	b.evMood, b.evUntil = "love", now.Add(time.Minute)
}
