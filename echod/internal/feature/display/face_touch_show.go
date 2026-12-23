//go:build !dot && !spot

package display

import (
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/touch"
)

// The Face clock style on the Show takes the touches on the face itself (face_bot_touch.go): the eyes
// follow a finger, a tap on an eye or the mouth does what it says, taps in a row annoy it, and a finger
// held on it pets it. A touch on the time and the date is the clock's, and does what Tap on the clock
// says, as it always has.

// faceOnClock is whether the clock the Show is set to is the bot Face.
func faceOnClock() bool {
	return config.Get().Screen.ClockStyle == styleFace && !bot.isClassic()
}

// faceTouch is a gesture of a finger on the Face clock; it reports whether the face took it.
func (d *Display) faceTouch(g touch.Gesture) bool {
	d.mu.Lock()
	on := d.faceHolds
	d.mu.Unlock()
	if !on {
		return false
	}
	now := time.Now()
	switch g.Kind {
	case touch.Tap:
		if !bot.inFace(g.X, g.Y) {
			return false
		}
		bot.touchTap(g.X, g.Y, now)
	case touch.Hold:
		if !bot.inFace(g.X, g.Y) {
			return false
		}
		bot.touchHold(g.X, g.Y, now)
	case touch.Drag:
		if !bot.fingerOnFace() {
			return false
		}
		bot.touchMove(g.X, g.Y, now)
	case touch.Release:
		if !bot.fingerOnFace() {
			return false
		}
		bot.touchUp(now)
	default:
		return false
	}
	d.wake()
	return true
}

// faceContact follows the finger on the Face clock with the eyes, from where it lands.
func (d *Display) faceContact(c touch.Contact) {
	if c.ID != 0 {
		return
	}
	d.mu.Lock()
	on := d.faceHolds
	d.mu.Unlock()
	now := time.Now()
	switch c.Phase {
	case touch.ContactDown:
		if !on || !bot.touchDown(c.X, c.Y, now) {
			return
		}
	case touch.ContactMove:
		if !bot.fingerOnFace() {
			return
		}
		bot.touchMove(c.X, c.Y, now)
	case touch.ContactUp, touch.ContactCancel:
		if !bot.fingerOnFace() {
			return
		}
		bot.touchUp(now)
	}
	d.wake()
}
