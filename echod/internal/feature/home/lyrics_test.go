package home

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
	"github.com/HuskerMinion/techo5/echod/internal/lib/lyrics"
)

// The words show only with the switch on and a source that says where the song is; the line is the one
// being sung at that point, and the time to the next is the wait for the next redraw.
func TestTheWordsFollowTheSong(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	f := Get()
	r := Radio{Title: "Winding Road", Artist: "The Made-Up Band"}
	rememberLyrics(r.Title+"\x00"+r.Artist, lyricsEntry{lines: []lyrics.Line{
		{At: 5 * time.Second, Text: "first"}, {At: 9 * time.Second, Text: "second"},
	}})
	start := time.Now()
	media.SetPosition(media.Position{Title: r.Title, At: start, Pos: 6 * time.Second, Dur: time.Minute, Rate: 1})
	t.Cleanup(media.ClearPosition)

	if _, ok := f.LyricNow(r, start); ok {
		t.Fatal("words shown with the switch off")
	}
	if err := config.Set().Home().Lyrics(true); err != nil {
		t.Fatal(err)
	}
	l, ok := f.LyricNow(r, start.Add(time.Second))
	if !ok || l.Line != "first" || l.Next != "second" || l.In != 2*time.Second {
		t.Errorf("at 7 s: %+v %v", l, ok)
	}
	if _, ok := f.LyricNow(Radio{Title: "Another Song", Artist: "Someone"}, start); ok {
		t.Error("words shown for a song whose position nobody gave")
	}
}

// Every line of the words with the one sung, or the reason there are none.
func TestAllTheWordsOrWhyNot(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	f := Get()
	r := Radio{Title: "Long Road", Artist: "The Made-Up Band"}
	key := r.Title + "\x00" + r.Artist
	start := time.Now()
	if w := f.WordsNow(r, start); w.State != WordsOff {
		t.Errorf("with the switch off: %+v", w)
	}
	if err := config.Set().Home().Lyrics(true); err != nil {
		t.Fatal(err)
	}
	media.ClearPosition()
	if w := f.WordsNow(r, start); w.State != WordsNoPlace {
		t.Errorf("with no position: %+v", w)
	}
	media.SetPosition(media.Position{Title: r.Title, At: start, Pos: 0, Dur: time.Minute, Rate: 1})
	t.Cleanup(media.ClearPosition)
	rememberLyrics(key, lyricsEntry{failed: time.Now()})
	if w := f.WordsNow(r, start); w.State != WordsFailed {
		t.Errorf("after a failed lookup: %+v", w)
	}
	rememberLyrics(key, lyricsEntry{})
	if w := f.WordsNow(r, start); w.State != WordsNone {
		t.Errorf("with none found: %+v", w)
	}
	rememberLyrics(key, lyricsEntry{lines: []lyrics.Line{{At: 5 * time.Second, Text: "first"}, {At: 9 * time.Second, Text: "second"}}})
	for after, want := range map[time.Duration]int{0: -1, 5 * time.Second: 0, 8 * time.Second: 0, 20 * time.Second: 1} {
		if w := f.WordsNow(r, start.Add(after)); w.State != WordsShown || len(w.Lines) != 2 || w.At != want {
			t.Errorf("at %v: %+v, want line %d", after, w, want)
		}
	}
}
