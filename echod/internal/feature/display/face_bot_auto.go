//go:build !dot

package display

import (
	"math/rand"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// The face's own behavior (face_bot.go), for when nobody has set a mood with face_mood (which is
// "auto"): it drifts into a mood of its own now and then, goes sleepy before the night and to sleep in
// it, reacts to what happens on the device, to a tap, and to how a voice turn went.

// botEvents is what the face is told of the device on each frame: enough to see things start and stop.
type botEvents struct {
	now                  time.Time
	phase                string // idle, listening, thinking, replying, lingering
	reply, failed        string
	ringing, call, alert bool // an alarm or timer ringing, a call or the doorbell, a notification pulsing
	tod                  string
}

// botNightLead is how long before the night the face goes sleepy, and after it stays content.
const botNightLead = 90 * time.Minute

// botTimeOfDay is the mood the time of day gives, or none: asleep in the night, sleepy in the hour and
// a half before it, content for the hour and a half after.
func botTimeOfDay(now time.Time) string {
	if nightNow(now) {
		return "sleep"
	}
	sc := config.Get().Screen
	hours := nightHoursSet()
	if hours == nightNever {
		return ""
	}
	if config.InNights(hours, sc.NightWeekend, now.Add(botNightLead)) {
		return "sleepy"
	}
	if config.InNights(hours, sc.NightWeekend, now.Add(-botNightLead)) {
		return "content"
	}
	return ""
}

// faceInUse is whether the face is what the clock or the turn screen shows: it keeps no account of
// the device otherwise.
func faceInUse() bool {
	sc := config.Get().Screen
	return sc.ClockStyle == styleFace || sc.TurnStyle == "face"
}

// event puts a mood on for a few seconds and plays a reaction over it. b.mu is held.
func (b *botFace) event(mood string, seconds float64, reaction string, now time.Time) {
	b.evMood, b.evUntil = mood, now.Add(time.Duration(seconds*float64(time.Second)))
	b.push(reaction, now)
}

// push starts a reaction, keeping no more than a few waiting. b.mu is held.
func (b *botFace) push(name string, now time.Time) {
	r, ok := botReactions[name]
	if !ok {
		r, ok = botTouchReactions[name]
	}
	if ok && len(b.reacts) < 16 {
		b.reacts = append(b.reacts, botRun{r, now})
	}
}

// observe is told how the device is on each frame, and answers what it sees start or stop.
func (b *botFace) observe(ev botEvents) {
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.prev
	b.prev, b.tod = ev, ev.tod
	if !b.seen {
		b.seen = true
		return
	}
	if ev.phase == "lingering" {
		if p.phase != "lingering" {
			b.lingerMood, b.lingerRx = botAnswerMood(ev.reply, ev.failed)
			b.push(b.lingerRx, ev.now)
		}
	} else {
		b.lingerMood, b.lingerRx = "", ""
	}
	switch {
	case p.ringing && !ev.ringing:
		b.event("relieved", 4, "nod", ev.now) // the ring is over: the page it covered is back
	case p.call && !ev.call:
		b.event("content", 4, "nod", ev.now)
	case !p.alert && ev.alert:
		b.event("surprised", 3, "pop", ev.now)
	}
}

// tap reacts to a touch on the face.
func (b *botFace) tap(now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.push([]string{"pop", "boing", "bounce", "wink"}[rand.Intn(4)], now)
}

// botAnswerMood is the mood, and the reaction, for the end of a turn: what was said (reply) or why
// there was none (failed). It goes by a few of the commonest turns of phrase, not by what they mean.
func botAnswerMood(reply, failed string) (mood, reaction string) {
	r := strings.ToLower(strings.TrimSpace(reply))
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(r, w) {
				return true
			}
		}
		return false
	}
	switch {
	case failed != "":
		return "worried", "shake"
	case r == "":
		return "happy", "nod" // done, with nothing to say about it
	case has("didn't catch", "didn't understand", "did not understand", "don't know", "do not know", "not sure", "couldn't find", "could not find"):
		return "confused", "shake"
	case has("sorry", "can't", "cannot", "unable to", "couldn't", "could not"):
		return "sad", "shake"
	case has("thank", "welcome", "hello", "good morning", "good evening", "good night", "hi there"):
		return "happy", "wink"
	case strings.HasSuffix(r, "?"):
		return "curious", "nod"
	case strings.HasSuffix(r, "!"):
		return "joy", "bounce"
	}
	return "content", "nod"
}

// The moods the face drifts into at rest, with how often, and the reactions that go with them now and then.
var botIdleMoods = []struct {
	mood     string
	weight   int
	reaction string
}{
	{"curious", 3, "nod"}, {"content", 3, "nod"}, {"happy", 2, "wink"}, {"thinking", 2, ""},
	{"bored", 1, "shake"}, {"smug", 1, "wink"}, {"sly", 1, "wink"}, {"relieved", 1, "nod"},
	{"focus", 1, ""}, {"surprised", 1, "pop"}, {"confused", 1, "shake"},
}

// pickIdle chooses a mood of its own for a few seconds, and when the next one is. b.mu is held.
func (b *botFace) pickIdle(now time.Time) {
	total := 0
	for _, m := range botIdleMoods {
		total += m.weight
	}
	n := rand.Intn(total)
	for _, m := range botIdleMoods {
		if n -= m.weight; n < 0 {
			b.idleMood = m.mood
			b.idleUntil = now.Add(time.Duration(botRand(6, 14) * float64(time.Second)))
			if m.reaction != "" && rand.Float64() < 0.5 {
				b.push(m.reaction, now.Add(900*time.Millisecond))
			}
			break
		}
	}
	b.nextIdle = b.idleUntil.Add(time.Duration(botRand(40, 120) * float64(time.Second)))
}
