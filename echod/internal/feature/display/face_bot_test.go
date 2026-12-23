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

func TestBotAnswerMood(t *testing.T) {
	for _, c := range []struct{ reply, failed, mood string }{
		{"", "no connection", "worried"},
		{"", "", "happy"},
		{"Sorry, I didn't catch that.", "", "confused"},
		{"I can't do that.", "", "sad"},
		{"You're welcome!", "", "happy"},
		{"Would you like the kitchen light too?", "", "curious"},
		{"It's 72 degrees and sunny!", "", "joy"},
		{"It is 72 degrees.", "", "content"},
	} {
		if mood, _ := botAnswerMood(c.reply, c.failed); mood != c.mood {
			t.Errorf("%q failed %q: %s, want %s", c.reply, c.failed, mood, c.mood)
		}
	}
	for _, mood := range []string{"worried", "happy", "confused", "sad", "curious", "joy", "content"} {
		if _, ok := botMoods[mood]; !ok {
			t.Errorf("answer mood %q is not a mood", mood)
		}
	}
	for _, m := range botIdleMoods {
		if _, ok := botMoods[m.mood]; !ok {
			t.Errorf("idle mood %q is not a mood", m.mood)
		}
		if _, ok := botReactions[m.reaction]; m.reaction != "" && !ok {
			t.Errorf("idle reaction %q is not a reaction", m.reaction)
		}
	}
}

func TestBotObserveEvents(t *testing.T) {
	b := newBot()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	ev := botEvents{now: now, phase: "idle"}
	b.observe(ev) // the first look starts nothing
	b.mu.Lock()
	if len(b.reacts) != 0 || b.evMood != "" {
		t.Fatal("the first frame started an event")
	}
	b.mu.Unlock()

	// A ring that ends: relieved for a few seconds, with a nod.
	ev.ringing = true
	b.observe(ev)
	ev.ringing, ev.now = false, now.Add(time.Second)
	b.observe(ev)
	b.mu.Lock()
	mood := b.moodFor(idlePhase, ev.now.Add(time.Second))
	late := b.moodFor(idlePhase, ev.now.Add(5*time.Second))
	n := len(b.reacts)
	b.mu.Unlock()
	if mood != "relieved" || late != "idle" || n != 1 {
		t.Errorf("after a ring: %s, then %s, %d reactions", mood, late, n)
	}

	// A notification starting: surprised.
	ev.alert, ev.now = true, now.Add(10*time.Second)
	b.observe(ev)
	b.mu.Lock()
	mood = b.moodFor(idlePhase, ev.now)
	b.mu.Unlock()
	if mood != "surprised" {
		t.Errorf("a notification gave %s", mood)
	}

	// A turn that ends: the answer's mood, until the turn is gone; and what was told still wins.
	ev.alert, ev.phase, ev.reply, ev.now = false, "lingering", "Sorry, I can't.", now.Add(30*time.Second)
	b.observe(ev)
	b.mu.Lock()
	sad := b.moodFor("lingering", ev.now)
	b.mu.Unlock()
	ev.phase, ev.now = "idle", now.Add(35*time.Second)
	b.observe(ev)
	b.mu.Lock()
	gone := b.lingerMood
	b.mu.Unlock()
	if sad != "sad" || gone != "" {
		t.Errorf("lingering gave %q, and %q is left after", sad, gone)
	}
	b.setMood("angry", 0, ev.now)
	ev.ringing = true
	b.observe(ev)
	ev.ringing = false
	b.observe(ev)
	b.mu.Lock()
	told := b.moodFor(idlePhase, ev.now)
	b.mu.Unlock()
	if told != "angry" {
		t.Errorf("a mood set by face_mood gave way to %q", told)
	}
	b.setMood("auto", 0, ev.now)
}

func TestBotTimeOfDayAndIdleMoods(t *testing.T) {
	b := newBot()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	b.observe(botEvents{now: now, phase: "idle", tod: "sleepy"})
	b.mu.Lock()
	got := b.moodFor(idlePhase, now)
	b.mu.Unlock()
	if got != "sleepy" {
		t.Errorf("the evening gave %q", got)
	}
	b.observe(botEvents{now: now, phase: "idle"})

	// Its own moods: one now and then, for a few seconds, then idle until the next.
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	v := &eqView{style: "face", phase: idlePhase}
	b.render(img, img.Rect, v, now, color.RGBA{})
	b.mu.Lock()
	b.nextIdle = now.Add(time.Second)
	b.mu.Unlock()
	b.render(img, img.Rect, v, now.Add(2*time.Second), color.RGBA{})
	b.mu.Lock()
	mood, until, next := b.idleMood, b.idleUntil, b.nextIdle
	b.mu.Unlock()
	if mood == "" || !until.After(now.Add(2*time.Second)) || !next.After(until) {
		t.Errorf("no mood of its own picked: %q until %v, next %v", mood, until, next)
	}
	// A face told to be idle stays idle, and a night's sleep is not interrupted by one.
	b2 := newBot()
	b2.setMood("idle", 0, now)
	b2.render(img, img.Rect, v, now, color.RGBA{})
	b2.mu.Lock()
	b2.nextIdle = now
	b2.mu.Unlock()
	b2.render(img, img.Rect, v, now.Add(time.Second), color.RGBA{})
	b2.mu.Lock()
	picked := b2.idleMood
	b2.mu.Unlock()
	if picked != "" {
		t.Errorf("a face set to idle picked %q", picked)
	}
}

func TestBotFaceTouch(t *testing.T) {
	b := newBot()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	img := image.NewRGBA(image.Rect(0, 0, 960, 480))
	band := image.Rect(32, 84, 500, 420)
	b.render(img, band, &eqView{style: "face", phase: idlePhase}, now, color.RGBA{})
	cx, cy := (band.Min.X+band.Max.X)/2, (band.Min.Y+band.Max.Y)/2
	u := float64(min(b.box.Dx(), b.box.Dy())) / 100

	if b.inFace(700, 200) || !b.inFace(cx, cy) {
		t.Fatal("the face is not where it was drawn")
	}
	b.mu.Lock()
	parts := map[string]string{
		"eyeL":  b.partAt(cx-int(botEyeX*u), cy+int(botEyeY*u)),
		"eyeR":  b.partAt(cx+int(botEyeX*u), cy+int(botEyeY*u)),
		"mouth": b.partAt(cx, cy+int(botMouthY*u)),
		"head":  b.partAt(cx, cy-int(45*u)),
	}
	b.mu.Unlock()
	for want, got := range parts {
		if want != got {
			t.Errorf("at the %s there is %s", want, got)
		}
	}

	// The eyes follow a finger to the left and up.
	if !b.touchDown(band.Min.X+5, band.Min.Y+5, now) {
		t.Fatal("a finger on the face was not taken")
	}
	b.mu.Lock()
	lx, ly := b.lookX, b.lookY
	b.mu.Unlock()
	if lx > -0.9 || ly > -0.9 {
		t.Errorf("the eyes look %.2f, %.2f for a finger at the top left", lx, ly)
	}
	b.touchUp(now)
	if b.fingerOnFace() {
		t.Error("the finger is still on the face after it lifted")
	}

	// An eye winks; taps in a row annoy it, then anger it, and a pause starts over.
	b.touchTap(cx+int(botEyeX*u), cy+int(botEyeY*u), now)
	b.mu.Lock()
	n := len(b.reacts)
	b.mu.Unlock()
	if n != 1 {
		t.Errorf("a tap on an eye started %d reactions", n)
	}
	for i := 1; i < 5; i++ {
		b.touchTap(cx, cy, now.Add(time.Duration(i)*300*time.Millisecond))
		b.mu.Lock()
		mood := b.moodFor(idlePhase, now.Add(time.Duration(i)*300*time.Millisecond))
		b.mu.Unlock()
		want := map[int]string{1: "idle", 2: "annoyed", 3: "annoyed", 4: "angry"}[i]
		if i == 1 {
			want = mood // the second tap is still a plain one
		}
		if mood != want {
			t.Errorf("tap %d gave %s, want %s", i+1, mood, want)
		}
	}
	later := now.Add(time.Minute)
	b.touchTap(cx, cy, later)
	b.mu.Lock()
	n, mood := b.tapN, b.moodFor(idlePhase, later)
	b.mu.Unlock()
	if n != 1 || mood == "angry" || mood == "annoyed" {
		t.Errorf("after a pause: tap %d, %s", n, mood)
	}

	// A held finger pets it for as long as it stays, and a little after.
	b.touchHold(cx, cy, later)
	b.mu.Lock()
	held := b.moodFor(idlePhase, later.Add(20*time.Second))
	b.mu.Unlock()
	b.touchUp(later.Add(20 * time.Second))
	b.mu.Lock()
	after := b.moodFor(idlePhase, later.Add(21*time.Second))
	gone := b.moodFor(idlePhase, later.Add(24*time.Second))
	b.mu.Unlock()
	if held != "love" || after != "love" || gone == "love" {
		t.Errorf("petting: %s while held, %s just after, %s later", held, after, gone)
	}
}
