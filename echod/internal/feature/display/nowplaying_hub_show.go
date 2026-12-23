//go:build !dot && !spot

package display

import (
	"image"
	"log/slog"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
)

// The fingers on Now Playing's Hub layout (render_nowplaying_hub.go), and the swipe in from the clock's
// left edge that opens the music.

// hubMenuIdle is how long the "more" card stays up untouched.
var hubMenuIdle = 8 * time.Second

// hubSceneLocked notes what the frame's page has controls for, and puts its "more" card in the frame, or
// away: it goes with the page, under anything that comes over it, and after hubMenuIdle. Called with
// d.mu held.
func (d *Display) hubSceneLocked(s *scene, now time.Time) {
	d.showingHub, d.showingHubC = s.hubMusic, hubControls{}
	if s.hubMusic {
		d.showingHubC = s.hubControls()
		if d.hubWords && d.showingHubC.words {
			s.hubWords, s.words = true, home.Get().WordsNow(s.radio, now)
		}
	} else if !s.playing && !s.paused {
		d.hubWords = false // the music is over: the next starts with its name
	}
	if d.hubMenuAt.IsZero() {
		return
	}
	if !s.hubMusic || !pageIdle(s.phase) || s.showDrawer || s.showSheet || now.Sub(d.hubMenuAt) > hubMenuIdle {
		d.hubMenuAt = time.Time{}
		return
	}
	s.hubMenu = true
}

// hubMenuTouched puts the card up, or keeps it up a while longer.
func (d *Display) hubMenuTouched() {
	d.mu.Lock()
	d.hubMenuAt = time.Now()
	d.mu.Unlock()
	d.wake()
	time.AfterFunc(hubMenuIdle+50*time.Millisecond, d.wake)
}

// hubWordsTurn puts the words up in place of the song's name, or away.
func (d *Display) hubWordsTurn() {
	d.mu.Lock()
	d.hubWords = !d.hubWords
	d.mu.Unlock()
	d.wake()
}

func (d *Display) hubMenuAway() {
	d.mu.Lock()
	d.hubMenuAt = time.Time{}
	d.mu.Unlock()
	d.wake()
}

// hubState is whether the last frame's page was Hub's, its controls, and whether its card is up.
func (d *Display) hubState() (up bool, c hubControls, menu bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	up = d.r != nil && d.showingPlaying && d.showingHub
	return up, d.showingHubC, up && !d.hubMenuAt.IsZero()
}

// hubTapFirst is the part of hubTap that is asked before the top band's rule, which leaves a tap there
// to the settings' swipe: the Library button, and any tap while the card is up.
func (d *Display) hubTapFirst(at image.Point) bool {
	up, c, menu := d.hubState()
	if !up {
		return false
	}
	if menu {
		d.hubMenuTap(at, c)
		return true
	}
	if b := d.r.hubLibrary(c.library); !b.Empty() && at.In(d.r.buttonReach(b)) {
		d.reopenLibrary(false)
		return true
	}
	return false
}

// hubTap is a tap on the page, which takes them all while it is up: a button's, the cover's, which turns
// between the song's name and its words, or play and pause anywhere else, as on the other layouts. With
// the words up a tap on them puts them away too.
func (d *Display) hubTap(at image.Point) bool {
	up, c, _ := d.hubState()
	if !up {
		return false
	}
	star, back, play, next, more := d.r.hubRow()
	cover, _ := d.r.hubMusicLayout()
	d.mu.Lock()
	words := d.hubWords
	d.mu.Unlock()
	switch {
	case at.In(d.r.buttonReach(star)):
		go d.favorite()
	case at.In(d.r.buttonReach(more)):
		d.hubMenuTouched()
	case at.In(d.r.buttonReach(back)):
		if c.spoken {
			spokenSkipBy(-spokenSkip)
		} else {
			d.skipMusic(-1)
		}
	case at.In(d.r.buttonReach(next)):
		if c.spoken {
			spokenSkipBy(spokenSkip)
		} else {
			d.skipMusic(+1)
		}
	case c.words && (at.In(cover) || words && at.In(d.r.hubWordsRect()) && !at.In(d.r.buttonReach(play))):
		d.hubWordsTurn()
	default:
		d.toggleMusic()
	}
	return true
}

// hubMenuTap is a tap while the card is up: what it chose, or anywhere off it, away. What is pressed
// more than once in a row leaves the card up.
func (d *Display) hubMenuTap(at image.Point, c hubControls) {
	card, items := d.r.hubMenuLayout(c)
	what := hubNone
	for _, it := range items {
		if at.In(it.r) {
			what = it.what
		}
	}
	switch what {
	case hubShuffle, hubRepeat, hubSpeed, hubBack15, hubForward30:
		d.hubMenuTouched()
	case hubNone:
		if at.In(card) {
			d.hubMenuTouched()
			return
		}
		d.hubMenuAway()
	default:
		d.hubMenuAway()
	}
	switch what {
	case hubShuffle:
		go home.Get().ToggleShuffle()
	case hubRepeat:
		go home.Get().CycleRepeat()
	case hubSpeed:
		d.spokenSpeedUp()
	case hubBack15:
		spokenSkipBy(-seekBack)
	case hubForward30:
		spokenSkipBy(seekForward)
	case hubQueue:
		d.reopenLibrary(true)
	case hubLyrics:
		d.hubWordsTurn()
	case hubVolume:
		d.openVolumeSlider()
	case hubStop:
		go d.endMusic()
	}
}

// leftEdgeSwipe is a swipe in from the clock's left edge: the dashboard, or a custom screen without one.
// With the swipe set to open music it is Now Playing while there is music, playing or paused, and
// otherwise the music library; and on Now Playing it is not taken, which leaves it to put the page away.
func (d *Display) leftEdgeSwipe() bool {
	if config.Get().Screen.SwipeMusic {
		d.mu.Lock()
		showing, music := d.showingPlaying, d.showingStrip || d.showingWord
		d.mu.Unlock()
		switch {
		case showing:
			return false
		case music:
			slog.Info("screen: now playing by a swipe from the left edge")
			d.showMusicPage()
			return true
		case nowPlayingLibraryWord() != "":
			slog.Info("screen: music library by a swipe from the left edge")
			d.reopenLibrary(false)
			d.mu.Lock()
			d.libSwiped = d.dashLibrary != nil
			d.mu.Unlock()
			return true
		}
		// No library to open: the dashboard, as without the setting.
	}
	return d.openDashboard() || d.openCustom("")
}

// swipedLibraryUp is whether the library is up and a swipe from the clock opened it.
func (d *Display) swipedLibraryUp() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.libSwiped && d.dashLibrary != nil
}
