//go:build !dot

package display

import (
	"fmt"
	"strings"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"
)

// The face's actions (face_bot.go): Home Assistant sets its mood, plays a reaction over it, sends its
// eyes somewhere and changes its colors. They act on the face wherever it is shown, the Face clock style
// and the Face turn screen.

func (d *Display) faceActions() []*esphome.Action {
	return []*esphome.Action{{
		Name:        "face_mood",
		Description: "Set the face's mood (idle, happy, sad, angry, sleepy, ...), auto to leave it to the face, or classic for the original face.",
		Args: []esphome.Arg{
			{Name: "mood", Type: esphome.ArgString, Example: "happy"},
			{Name: "seconds", Type: esphome.ArgInt, Description: "Give the face back to itself (auto) after this long; 0 to stay."},
		},
		Run: func(c esphome.Call) (any, error) {
			if !bot.setMood(c.String("mood"), float64(c.Int("seconds")), time.Now()) {
				return nil, fmt.Errorf("face: no mood %q; one of auto, classic, %s", c.String("mood"), strings.Join(botMoodOrder, ", "))
			}
			d.wake()
			return nil, nil
		},
	}, {
		Name:        "face_react",
		Description: "Play a reaction over the face's mood: blink, wink, nod, shake, bounce, pop, boing, spin or jitter. Several at once, separated by commas, stack.",
		Args:        []esphome.Arg{{Name: "reaction", Type: esphome.ArgString, Example: "nod"}},
		Run: func(c esphome.Call) (any, error) {
			names := strings.FieldsFunc(c.String("reaction"), func(r rune) bool { return r == ',' || r == ' ' })
			if len(names) == 0 || !bot.react(names, time.Now()) {
				return nil, fmt.Errorf("face: no such reaction %q; one of %s", c.String("reaction"), strings.Join(botReactionOrder, ", "))
			}
			d.wake()
			return nil, nil
		},
	}, {
		Name:        "face_look",
		Description: "Send the face's eyes to x, y, from -1 to 1 (left and up are negative), for a few seconds.",
		Args: []esphome.Arg{
			{Name: "x", Type: esphome.ArgFloat, Example: "-0.8"},
			{Name: "y", Type: esphome.ArgFloat, Example: "0.3"},
			{Name: "seconds", Type: esphome.ArgFloat, Description: "How long to look there; the default is under a second."},
		},
		Run: func(c esphome.Call) (any, error) {
			bot.look(float64(c.Float("x")), float64(c.Float("y")), float64(c.Float("seconds")), time.Now())
			d.wake()
			return nil, nil
		},
	}, {
		Name:        "face_theme",
		Description: "Set the face's colors: bare, default, inverted, acid, sky, amber, or #rrggbb for that color on a black head.",
		Args:        []esphome.Arg{{Name: "theme", Type: esphome.ArgString, Example: "sky"}},
		Run: func(c esphome.Call) (any, error) {
			if !bot.setTheme(c.String("theme")) {
				return nil, fmt.Errorf("face: no theme %q; one of %s, or #rrggbb", c.String("theme"), strings.Join(botThemeOrder, ", "))
			}
			d.wake()
			return nil, nil
		},
	}}
}
