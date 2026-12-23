//go:build !dot

package display

import (
	"image"
	"image/color"
	"math"
	"time"
)

// The Face clock style: the Face turn screen's face (turn_face.go) as the home screen, at rest. It
// blinks, and now and then looks somewhere else. Between those it is still, so it is drawn once a
// second like a clock and only fast while something on it moves.

const (
	// idlePhase is the face at rest on the home screen; it is no voice turn's phase.
	idlePhase = "resting"
	// idleFrameFast is the pace while the eyes move.
	idleFrameFast = 50 * time.Millisecond
	// How often the eyes look somewhere else, across and up and down, in seconds.
	idleGlanceX, idleGlanceY = 3.7, 5.3
	idleBlinkEvery           = 4.2
	// idleSettle is how long after a new glance the eyes are still easing to it; idleLead is how far
	// ahead of one the drawing starts, so the eyes ease from where they were rather than jump.
	idleSettle = 0.6
	idleLead   = 0.06
)

// idleLook is the face at rest at t, in seconds.
func idleLook(f faceLook, t float64) faceLook {
	f.lookX = glance(t, idleGlanceX, 0.045)
	f.lookY = glance(t+23, idleGlanceY, 0.02)
	f.mouthSmile = 0.018
	f.blinkEvery = idleBlinkEvery
	return f
}

// faceSeconds is now as drawFace counts it.
func faceSeconds(now time.Time) float64 { return float64(now.UnixMilli()%(1<<40)) / 1000 }

// idleFaceWait is how long the face at rest, drawn at now, can stay as it is: a short frame while it
// blinks or looks elsewhere, else until the next of those or the next second, for the time under it.
func idleFaceWait(now time.Time) time.Duration {
	if !bot.isClassic() {
		return bot.wait(now)
	}
	t := faceSeconds(now)
	// Still easing out of the last voice turn's expression.
	want, have := idleLook(faceRest, t), faceState.look
	if math.Abs(have.happy-want.happy) > 0.02 || math.Abs(have.eyeH-want.eyeH) > 0.003 ||
		math.Abs(have.tilt-want.tilt) > 0.003 || math.Abs(have.lookX-want.lookX) > 0.002 ||
		math.Abs(have.lookY-want.lookY) > 0.002 || have.dots > 0.02 {
		return idleFrameFast
	}
	wait := now.Truncate(time.Second).Add(time.Second).Sub(now).Seconds()
	// until is a start of movement in s seconds, lasting long seconds: false while it is happening.
	until := func(s, long float64) bool {
		if s <= 0 && s > -long {
			return false
		}
		if s > 0 {
			wait = min(wait, s)
		}
		return true
	}
	for _, g := range []struct{ t, every float64 }{{t, idleGlanceX}, {t + 23, idleGlanceY}} {
		since := math.Mod(g.t, g.every)
		if since < idleSettle || !until(g.every-since-idleLead, idleLead) {
			return idleFrameFast
		}
	}
	// Blinks, as blinkAt times them: this stretch's (which may be double) and the next one's.
	n := math.Floor(t / idleBlinkEvery)
	for _, k := range []float64{n, n + 1} {
		start := k*idleBlinkEvery + faceHash(k)*idleBlinkEvery*0.6
		long := 0.2
		if faceHash(k+0.5) >= 0.7 {
			long = 0.52
		}
		// One more frame past its end, so the eyes are left open.
		if !until(start-t, long) {
			return idleFrameFast
		}
	}
	return max(time.Duration(wait*float64(time.Second)), idleFrameFast)
}

// drawIdleFace draws the resting face in the middle of area. The classic face fills about half the
// height of the box it is drawn in, so the box is taller than area.
func drawIdleFace(dst *image.RGBA, area image.Rectangle, now time.Time, ground color.RGBA) {
	// The bot face sizes its own box to the area (face_bot.go).
	if !bot.isClassic() {
		drawFace(dst, area, &eqView{style: "face", phase: idlePhase}, now, ground)
		return
	}
	cx, cy := (area.Min.X+area.Max.X)/2, (area.Min.Y+area.Max.Y)/2
	half := min(area.Dy()*3/2, area.Dx()) / 2
	drawFace(dst, image.Rect(cx-half, cy-half, cx+half, cy+half),
		&eqView{style: "face", phase: idlePhase}, now, ground)
}
