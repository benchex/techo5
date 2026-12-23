//go:build !dot

package display

import (
	"image"
	"image/color"
	"testing"
	"time"
)

func TestBotFaceTables(t *testing.T) {
	if len(botMoods) != 30 || len(botMoodOrder) != 30 {
		t.Fatalf("%d moods, %d in order; BBot has 30", len(botMoods), len(botMoodOrder))
	}
	for _, n := range botMoodOrder {
		if _, ok := botMoods[n]; !ok {
			t.Errorf("mood %q is in the order but not the table", n)
		}
	}
	if len(botReactions) != 9 || len(botReactionOrder) != 9 {
		t.Fatalf("%d reactions; BBot has 9", len(botReactions))
	}
	for _, n := range botReactionOrder {
		if botReactions[n].dur <= 0 {
			t.Errorf("reaction %q has no length", n)
		}
	}
	for _, n := range botThemeOrder {
		if _, ok := botThemeFor(n); !ok {
			t.Errorf("theme %q is listed but unknown", n)
		}
	}
	if th, ok := botThemeFor("#ff8000"); !ok || th.ink != (color.RGBA{255, 128, 0, 255}) || !th.disc {
		t.Errorf("#ff8000 is %+v, %v", th, ok)
	}
	for _, bad := range []string{"", "#12345", "#gg0000", "mauve"} {
		if _, ok := botThemeFor(bad); ok {
			t.Errorf("theme %q should not be accepted", bad)
		}
	}
}

func TestBotFaceMoveAndSettle(t *testing.T) {
	b := newBot()
	img := image.NewRGBA(image.Rect(0, 0, 200, 200))
	v := &eqView{style: "face", phase: idlePhase}
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	b.render(img, img.Rect, v, now, color.RGBA{})
	if !b.setMood("angry", 0, now) || b.setMood("nonsense", 0, now) {
		t.Fatal("mood names are not checked")
	}
	if !b.react([]string{"nod", "spin"}, now) || b.react([]string{"nod", "wiggle"}, now) {
		t.Fatal("reaction names are not checked")
	}
	if w := b.wait(now); w != idleFrameFast {
		t.Fatalf("a face about to move waits %v", w)
	}
	// Frames at 50 ms for ten seconds: the mood is reached and the reactions are over.
	for i := 1; i <= 200; i++ {
		b.render(img, img.Rect, v, now.Add(time.Duration(i)*50*time.Millisecond), color.RGBA{})
	}
	b.mu.Lock()
	lidT, tilt, runs := b.shape[pLidT].x, b.shape[pTilt].x, len(b.reacts)
	b.mu.Unlock()
	if lidT != botMoods["angry"][pLidT] || tilt != botMoods["angry"][pTilt] {
		t.Errorf("angry not reached: lid %v tilt %v", lidT, tilt)
	}
	if runs > 1 { // a blink of its own may be under way
		t.Errorf("%d reactions still running after ten seconds", runs)
	}
}

func TestBotFaceMoodExpires(t *testing.T) {
	b := newBot()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	b.setMood("sleepy", 5, now)
	b.mu.Lock()
	early, late := b.moodFor(idlePhase, now.Add(4*time.Second)), b.moodFor(idlePhase, now.Add(6*time.Second))
	b.mu.Unlock()
	if early != "sleepy" || late != "idle" {
		t.Errorf("mood for five seconds was %q at 4 s and %q at 6 s", early, late)
	}
	b.setMood("classic", 0, now)
	if !b.isClassic() {
		t.Error("classic not set")
	}
	b.setMood("happy", 0, now)
	if b.isClassic() {
		t.Error("a mood did not leave classic")
	}
}

func TestBotFaceDrawsInTheBand(t *testing.T) {
	for _, th := range botThemeOrder {
		b := newBot()
		b.setTheme(th)
		img := image.NewRGBA(image.Rect(0, 0, 300, 300))
		band := image.Rect(50, 50, 250, 250)
		b.render(img, band, &eqView{style: "face", phase: idlePhase}, time.Now(), color.RGBA{})
		lit := 0
		for y := 0; y < 300; y++ {
			for x := 0; x < 300; x++ {
				if img.RGBAAt(x, y) != (color.RGBA{}) {
					lit++
					if x < 20 || x >= 280 {
						t.Fatalf("%s: drawn at %d,%d, far outside its band", th, x, y)
					}
				}
			}
		}
		if lit == 0 {
			t.Errorf("%s: nothing drawn", th)
		}
	}
}
