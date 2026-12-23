//go:build !dot && !spot

package display

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
	"github.com/HuskerMinion/techo5/echod/internal/feature/timer"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/touch"
	"github.com/HuskerMinion/techo5/echod/internal/lib/lyrics"
)

func hubScene() scene {
	at := time.Date(2026, 9, 16, 14, 7, 0, 0, time.Local)
	return scene{now: at, phase: "idle", nowPlaying: true, hubMusic: true, playing: true, libraryWord: "Library", queue: true, seek: true,
		radio: home.Radio{Now: "Music Assistant", Title: "After the Rain", Artist: "The Glass Hours", Album: "Low Tide",
			Thumb: previewMusicCover(), Modes: home.PlayModes{Entity: "media_player.kitchen", CanShuffle: true, CanRepeat: true, Shuffle: true, Repeat: "one"}},
		musicPosition: media.Position{At: at, Pos: 86 * time.Second, Dur: 222 * time.Second, Rate: 1}}
}

// hubSized is s with its cover at the size the page draws it, as the display hands it over.
func hubSized(r *renderer, s scene) scene {
	cover, _ := r.hubMusicLayout()
	var sized screenSized
	s.radio.Thumb = sized.of(s.radio.Thumb, cover.Dx(), cover.Dy())
	return s
}

// The Hub page in the states it has, on each panel. NOW_HUB_OUT keeps the pictures.
func TestHubPageDraws(t *testing.T) {
	useConfig(t, filepath.Join(t.TempDir(), "state.json"))
	if err := config.Set().Home().Lyrics(true); err != nil {
		t.Fatal(err)
	}
	with := func(f func(*scene)) scene { s := hubScene(); f(&s); return s }
	cases := map[string]scene{
		"playing": hubScene(),
		"menu":    with(func(s *scene) { s.hubMenu = true }),
		"paused":  with(func(s *scene) { s.playing, s.paused = false, true }),
		"long": with(func(s *scene) {
			s.radio.Title, s.radio.Artist = "A Very Long Track Title That Wraps Across the Screen and On", "The Glass Hours and Several of Their Friends"
			s.radio.Now = "Music Assistant  ·  Some Radio Station"
		}),
		"nocover": with(func(s *scene) { s.radio.Thumb = nil; s.musicPosition = media.Position{} }),
		"starting": with(func(s *scene) {
			s.radio = home.Radio{Chosen: "KXYZ 101.1"}
			s.playing = false
			s.musicPosition = media.Position{}
		}),
		"timers": with(func(s *scene) {
			s.timers = []timer.Countdown{{Name: "Pasta", Total: time.Hour, Left: 7*time.Minute + 42*time.Second, Active: true}, {Name: "Tea", Total: time.Hour, Left: 9 * time.Minute, Active: true}}
		}),
		"book":        with(func(s *scene) { s.spoken, s.speed, s.hubMenu = true, 1.25, true }),
		"words":       with(func(s *scene) { s.hubWords, s.words = true, hubTestWords(3) }),
		"words-start": with(func(s *scene) { s.hubWords, s.words = true, hubTestWords(-1) }),
		"words-gap":   with(func(s *scene) { s.hubWords, s.words = true, hubTestWords(5) }),
		"words-end":   with(func(s *scene) { s.hubWords, s.words = true, hubTestWords(8) }),
		"words-menu":  with(func(s *scene) { s.hubWords, s.hubMenu, s.words = true, true, hubTestWords(3) }),
		"words-none":  with(func(s *scene) { s.hubWords, s.words = true, home.Words{State: home.WordsNone} }),
		"words-place": with(func(s *scene) { s.hubWords, s.words = true, home.Words{State: home.WordsNoPlace} }),
		"volume":      with(func(s *scene) { s.volSlider = volumeSliderView{open: true} }),
	}
	for _, panel := range []image.Point{{960, 480}, {1280, 800}, {1920, 1080}} {
		for name, s := range cases {
			r := newRenderer(image.NewRGBA(image.Rectangle{Max: panel}))
			r.draw(hubSized(r, s))
			if dir := os.Getenv("NOW_HUB_OUT"); dir != "" {
				f, err := os.Create(filepath.Join(dir, "hub-"+name+"-"+map[int]string{960: "show5", 1280: "show8", 1920: "skylight"}[panel.X]+".png"))
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(f, r.dst); err != nil {
					t.Fatal(err)
				}
				f.Close()
			}
		}
	}
}

// Nothing on the page overlaps or leaves the panel, and every button is a finger's width.
func TestHubPageLayout(t *testing.T) {
	for _, panel := range []image.Point{{960, 480}, {1280, 800}, {1920, 1080}} {
		r := newRenderer(image.NewRGBA(image.Rectangle{Max: panel}))
		cover, details := r.hubMusicLayout()
		star, back, play, next, more := r.hubRow()
		lib := r.hubLibrary("Bibliothèque")
		bar := image.Rect(details.Min.X, r.hubBarY()-r.s(seekReach), details.Max.X, r.hubBarY()+r.s(28))
		parts := []image.Rectangle{cover, lib, bar, star, back, play, next, more}
		for i, a := range parts {
			if a.Empty() || !a.In(r.dst.Rect) {
				t.Errorf("%v: part %d is %v", panel, i, a)
			}
			for j, b := range parts[:i] {
				if a.Overlaps(b) {
					t.Errorf("%v: parts %d and %d overlap: %v %v", panel, i, j, a, b)
				}
			}
		}
		full := hubControls{queue: true, words: true, spoken: true, seek: true, speed: "1x", modes: hubScene().radio.Modes}
		card, items := r.hubMenuLayout(full)
		if len(items) != 9 || !card.In(details) {
			t.Errorf("%v: %d choices on %v, in %v", panel, len(items), card, details)
		}
		for i, a := range items {
			if !a.r.In(card) || a.r.Dx() < r.s(72) || a.r.Dy() < r.s(72) {
				t.Errorf("%v: choice %d at %v on %v", panel, i, a.r, card)
			}
			for _, b := range items[:i] {
				if a.r.Overlaps(b.r) {
					t.Errorf("%v: choices overlap: %v %v", panel, a.r, b.r)
				}
			}
		}
	}
}

// White reads on the ground whatever the cover is: at least 7:1, and the quiet words 4.5:1.
func TestHubWordsReadOnAnyCover(t *testing.T) {
	for _, c := range []color.RGBA{{255, 255, 255, 255}, {0, 0, 0, 255}, {255, 230, 0, 255}, {0, 255, 255, 255}, {255, 0, 0, 255}, {128, 128, 128, 255}} {
		img := image.NewRGBA(image.Rect(0, 0, 40, 40))
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
		}
		tint := hubTintFrom(img)
		ratio := func(ink color.RGBA) float64 { return (hubLuminance(ink) + 0.05) / (hubLuminance(tint) + 0.05) }
		if w, q := ratio(hubWhite), ratio(mix(tint, hubWhite, 0.78)); w < 7 || q < 4.5 {
			t.Errorf("cover %v, ground %v: white %.1f:1, quiet %.1f:1", c, tint, w, q)
		}
	}
}

// A new cover takes the place of the one kept.
func TestHubKeepsNoOldCover(t *testing.T) {
	r := testRenderer()
	s := hubSized(r, hubScene())
	r.draw(s)
	plain := testRenderer()
	s.radio.Thumb = nil
	r.draw(s)
	plain.draw(s)
	if box, differs := diffBox(r, plain); differs {
		t.Errorf("the old cover still shows over %v", box)
	}
}

func hubDisplay(t *testing.T) (*Display, *stationStepState) {
	t.Helper()
	d, _ := volumeSwipeDisplay(t)
	d.showingPlaying, d.showingHub, d.showingHubC = true, true, hubScene().hubControls()
	st := &stationStepState{radio: home.Radio{Configured: true, Now: "Music Assistant", Title: "Africa", Playing: true, MA: true}, skipReaches: true}
	stubStationStep(t, st)
	return d, st
}

func hubMenuUp(d *Display) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return !d.hubMenuAt.IsZero()
}

func TestHubButtons(t *testing.T) {
	d, st := hubDisplay(t)
	_, back, _, next, more := d.r.hubRow()
	tapRect(d, next)
	tapRect(d, back)
	if want := []media.Transport{media.TransportNext, media.TransportPrevious}; !slices.Equal(st.transports, want) {
		t.Errorf("sent %v, want %v", st.transports, want)
	}
	tapRect(d, more)
	if !hubMenuUp(d) {
		t.Fatal("the more button did not open its card")
	}
	// Under the card, forward is not a button: a tap off the card only puts it away.
	cover, _ := d.r.hubMusicLayout()
	tapRect(d, cover)
	if hubMenuUp(d) || len(st.transports) != 2 {
		t.Errorf("a tap on the cover left the card up (%v) or sent %v", hubMenuUp(d), st.transports)
	}
	// Volume opens the slider and closes the card.
	tapRect(d, more)
	_, items := d.r.hubMenuLayout(d.showingHubC)
	for _, it := range items {
		if it.what == hubVolume {
			tapRect(d, it.r)
		}
	}
	d.mu.Lock()
	slider := d.vslider.open
	d.mu.Unlock()
	if !slider || hubMenuUp(d) {
		t.Errorf("volume: slider %v, card %v", slider, hubMenuUp(d))
	}
}

// The card goes when it is left alone, and when the page does.
func TestHubMenuGoes(t *testing.T) {
	d, _ := hubDisplay(t)
	now := time.Now()
	for name, c := range map[string]struct {
		s    scene
		at   time.Time
		stay bool
	}{
		"just opened":  {hubScene(), now, true},
		"left alone":   {hubScene(), now.Add(-hubMenuIdle - time.Second), false},
		"page gone":    {scene{phase: "idle"}, now, false},
		"drawer":       {func() scene { s := hubScene(); s.showDrawer = true; return s }(), now, false},
		"being spoken": {func() scene { s := hubScene(); s.phase = "listening"; return s }(), now, false},
	} {
		d.hubMenuAt = c.at
		s := c.s
		d.hubSceneLocked(&s, now)
		if s.hubMenu != c.stay || d.hubMenuAt.IsZero() == c.stay {
			t.Errorf("%s: card in the frame %v, want %v", name, s.hubMenu, c.stay)
		}
	}
}

// swipeMusic is a Show with a dashboard and Music Assistant, and the left swipe set to open music.
func swipeMusic(t *testing.T) *Display {
	t.Helper()
	noLibrary(t)
	d, _ := volumeSwipeDisplay(t)
	_ = config.Set().Dashboard().Mode(config.DashboardDrawn)
	_ = config.Set().Screen().SwipeMusic(true)
	libLast.Store(nil)
	t.Cleanup(func() { libLast.Store(nil) })
	libFakeMA(t)
	libIsOwn = func(string) bool { return true }
	return d
}

var fromLeft = touch.Gesture{Kind: touch.SwipeRight, X: 20, Y: 240}

func dashUp(d *Display) bool { d.mu.Lock(); defer d.mu.Unlock(); return d.dash }

func TestLeftSwipeIsTheDashboardUnlessSet(t *testing.T) {
	d := swipeMusic(t)
	_ = config.Set().Screen().SwipeMusic(false)
	d.gesture(fromLeft)
	if !dashUp(d) || libUp(d) != nil {
		t.Errorf("dashboard %v, library %v", dashUp(d), libUp(d) != nil)
	}
}

// With nothing playing the swipe opens the library, and Done or the same swipe again is the clock.
func TestLeftSwipeOpensTheLibraryAndGoesBack(t *testing.T) {
	d := swipeMusic(t)
	d.gesture(fromLeft)
	if libUp(d) == nil || !d.swipedLibraryUp() {
		t.Fatal("the swipe did not open the library")
	}
	// Over the dashboard a finger is followed, rather than reported as a swipe once it is one.
	d.dashShowing = true
	d.gesture(touch.Gesture{Kind: touch.Hold, X: 20, Y: 240, Moved: true})
	d.gesture(touch.Gesture{Kind: touch.Release, X: 300, Y: 240})
	if dashUp(d) || libUp(d) != nil {
		t.Errorf("after the second swipe: dashboard %v, library %v", dashUp(d), libUp(d) != nil)
	}
	d.dashShowing = false
	d.gesture(fromLeft)
	d.r.draw(scene{now: time.Now(), phase: "idle", showDash: true, dashMode: config.DashboardDrawn, dashLibrary: d.libraryViewNow()})
	d.r.zmu.Lock()
	var done image.Rectangle
	for _, z := range d.r.libZones {
		if z.kind == libPartDone {
			done = z.r
		}
	}
	d.r.zmu.Unlock()
	d.libraryTap((done.Min.X+done.Max.X)/2, (done.Min.Y+done.Max.Y)/2)
	if dashUp(d) || libUp(d) != nil {
		t.Errorf("after Done: dashboard %v, library %v", dashUp(d), libUp(d) != nil)
	}
	// One opened from the dashboard still leaves by Done to the dashboard.
	d.openDashboard()
	if d.reopenLibrary(false); d.swipedLibraryUp() {
		t.Error("a library opened from the dashboard counts as opened by the swipe")
	}
}

// With music in the strip the swipe is Now Playing, and on Now Playing it is the clock.
func TestLeftSwipeOpensNowPlayingAndPutsItAway(t *testing.T) {
	d := swipeMusic(t)
	stubStationStep(t, &stationStepState{radio: home.Radio{Configured: true, Now: "Music Assistant", Title: "Africa", Playing: true, MA: true}})
	d.showingStrip, d.away = true, true
	d.gesture(fromLeft)
	if d.away || dashUp(d) || libUp(d) != nil {
		t.Errorf("away %v, dashboard %v, library %v", d.away, dashUp(d), libUp(d) != nil)
	}
	d.showingStrip, d.showingPlaying = false, true
	d.gesture(fromLeft)
	if !d.away || dashUp(d) || libUp(d) != nil {
		t.Errorf("on the page: away %v, dashboard %v, library %v", d.away, dashUp(d), libUp(d) != nil)
	}
}

// The layout setting: each choice reads back, and Hub keeps Modern on for a version without it.
func TestMusicLayoutSetting(t *testing.T) {
	useConfig(t, filepath.Join(t.TempDir(), "state.json"))
	for _, i := range []int{2, 1, 2, 0} {
		if err := setMusicLayout(i); err != nil {
			t.Fatal(err)
		}
		if got := musicLayoutIndex(); got != i {
			t.Errorf("chose %d, reads %d", i, got)
		}
		if sc := config.Get().Screen; i == 2 && !sc.ModernNowPlaying {
			t.Error("Hub without Modern under it")
		}
	}
	if len(musicLayoutChoices()) != 3 {
		t.Errorf("choices %v", musicLayoutChoices())
	}
}

func hubTestWords(at int) home.Words {
	w := home.Words{State: home.WordsShown, At: at}
	for i, t := range []string{"The gutters filled by half past nine", "And nobody came to the door", "I counted the lamps along the line",
		"Till I couldn't count them any more, not one", "So leave the kitchen light", "", "We'll dry out in the morning", "After the rain", "After the rain"} {
		w.Lines = append(w.Lines, lyrics.Line{At: time.Duration(i*5) * time.Second, Text: t})
	}
	return w
}

// With lyrics on, a tap on the cover or the card's choice puts the words up, and a tap on the cover or on
// the words puts them away; with lyrics off the cover is play and pause, as it is elsewhere.
func TestHubCoverTurnsToTheWords(t *testing.T) {
	d, st := hubDisplay(t)
	cover, _ := d.r.hubMusicLayout()
	tapRect(d, cover)
	if d.hubWords {
		t.Fatal("the words came up with lyrics off")
	}
	d.showingHubC.words = true
	sent := len(st.transports)
	for _, b := range []image.Rectangle{cover, cover} {
		was := d.hubWords
		if tapRect(d, b); d.hubWords == was {
			t.Errorf("a tap on the cover left the words up %v", was)
		}
	}
	tapRect(d, cover)
	if tapRect(d, d.r.hubWordsRect()); d.hubWords {
		t.Error("a tap on the words left them up")
	}
	_, _, _, _, more := d.r.hubRow()
	tapRect(d, more)
	_, items := d.r.hubMenuLayout(d.showingHubC)
	for _, it := range items {
		if it.what == hubLyrics {
			tapRect(d, it.r)
		}
	}
	if !d.hubWords || hubMenuUp(d) {
		t.Errorf("the card's Lyrics: words %v, card still up %v", d.hubWords, hubMenuUp(d))
	}
	if len(st.transports) != sent {
		t.Errorf("turning to the words also sent %v", st.transports[sent:])
	}
}

// The words stay from song to song, through what covers the page, and end with the music.
func TestHubWordsStayUntilTheMusicEnds(t *testing.T) {
	d, _ := hubDisplay(t)
	if err := config.Set().Home().Lyrics(true); err != nil {
		t.Fatal(err)
	}
	d.hubWords = true
	s := hubScene()
	if d.hubSceneLocked(&s, time.Now()); !s.hubWords {
		t.Error("the words are not on the page")
	}
	covered := scene{phase: "idle", playing: true}
	if d.hubSceneLocked(&covered, time.Now()); !d.hubWords {
		t.Error("the words went while the music plays")
	}
	over := scene{phase: "idle"}
	if d.hubSceneLocked(&over, time.Now()); d.hubWords {
		t.Error("the words outlived the music")
	}
}

// Whatever line is sung, it is on the page and the words stay between the top row and the buttons.
func TestHubWordsKeepTheirPlace(t *testing.T) {
	for _, panel := range []image.Point{{960, 480}, {1280, 800}, {1920, 1080}} {
		s := hubScene()
		s.hubWords, s.words = true, home.Words{State: home.WordsShown, At: -1}
		empty := newRenderer(image.NewRGBA(image.Rectangle{Max: panel}))
		empty.draw(hubSized(empty, s))
		for at := range 9 {
			s.words = hubTestWords(at)
			r := newRenderer(image.NewRGBA(image.Rectangle{Max: panel}))
			r.draw(hubSized(r, s))
			box, differs := diffBox(r, empty)
			if room := r.hubWordsRect(); !differs || !box.In(image.Rect(room.Min.X-r.s(4), room.Min.Y, room.Max.X+r.s(4), room.Max.Y)) {
				t.Errorf("%v line %d: words over %v, room %v", panel, at, box, room)
			}
			white := 0
			for y := box.Min.Y; y < box.Max.Y; y++ {
				for x := box.Min.X; x < box.Max.X; x++ {
					if r.dst.RGBAAt(x, y) == hubWhite {
						white++
					}
				}
			}
			if white == 0 {
				t.Errorf("%v: line %d is not shown as the one sung", panel, at)
			}
		}
	}
}
