//go:build !dot && !spot

package display

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/vector"

	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/feature/timer"
)

// Now Playing's Hub layout: a cover nearly as tall as the screen on a ground of the cover's own color,
// and beside it the song, who plays it and its album, the bar, and five round buttons large enough to
// find from across a counter. What is reached for less often is on a card behind the last of them.
// Where everything is, drawing and touch both take from here (nowplaying_hub_show.go).

const (
	// hubLeastHigh is the least height the layout is for, in the Show 5's pixels: the cover and a margin.
	hubLeastHigh = 440
	// hubSide is the cover's side, in the Show 5's pixels.
	hubSide = 400
	// hubTintMost is the most luminance the ground may have, for white words to read on it at better
	// than 7:1 and the quiet ones at better than 4.5:1.
	hubTintMost = 0.075
)

var (
	hubWhite = color.RGBA{255, 255, 255, 255}
	hubBlack = color.RGBA{0, 0, 0, 255}
	hubStar  = color.RGBA{255, 205, 90, 255}
	// hubPlain is the ground with no cover to take one from.
	hubPlain = color.RGBA{44, 56, 72, 255}
)

// hubControls is what the page has controls for besides back, play, forward and the star.
type hubControls struct {
	library             string // the Library button's word, empty for no button
	queue, spoken, seek bool
	words               bool // the song's words can be asked for: Lyrics is on, and it is a song
	speed               string
	modes               home.PlayModes
}

func (s scene) hubControls() hubControls {
	return hubControls{library: s.libraryWord, queue: s.queue && !s.spoken, spoken: s.spoken, seek: s.seek,
		words: home.LyricsOn() && !s.spoken, speed: speedWord(s.speed), modes: s.modes()}
}

// hubMusicLayout is the cover, and the column beside it for everything else.
func (r *renderer) hubMusicLayout() (cover, details image.Rectangle) {
	side := min(r.s(hubSide), r.h-2*r.s(20))
	top := (r.h - side) / 2
	cover = image.Rect(r.margin, top, r.margin+side, top+side)
	details = image.Rect(cover.Max.X+r.s(36), top, r.w-r.margin, top+side)
	return
}

// hubRow is the row of round buttons at the foot of the column.
func (r *renderer) hubRow() (star, back, play, next, more image.Rectangle) {
	_, details := r.hubMusicLayout()
	mid := details.Max.Y - r.s(48)
	sizes := [5]int{r.s(60), r.s(72), r.s(96), r.s(72), r.s(60)}
	room := details.Dx()
	for _, n := range sizes {
		room -= n
	}
	var at [5]image.Rectangle
	x := details.Min.X
	for i, n := range sizes {
		left := x + room*i/4
		at[i] = image.Rect(left, mid-n/2, left+n, mid-n/2+n)
		x += n
	}
	return at[0], at[1], at[2], at[3], at[4]
}

// hubLibrary is the Library button, at the right of the column's top row; empty with no word for it.
func (r *renderer) hubLibrary(word string) image.Rectangle {
	if word == "" {
		return image.Rectangle{}
	}
	_, details := r.hubMusicLayout()
	w := min(r.s(14)+r.s(24)+r.s(7)+r.width(r.micro, word)+r.s(16), details.Dx()/2)
	return image.Rect(details.Max.X-w, details.Min.Y, details.Max.X, details.Min.Y+r.s(44))
}

// hubBarY is the middle of the bar.
func (r *renderer) hubBarY() int {
	_, details := r.hubMusicLayout()
	return details.Max.Y - r.s(146)
}

// The choices on the page's "more" card.
type hubChoice int

const (
	hubNone hubChoice = iota
	hubShuffle
	hubRepeat
	hubQueue
	hubLyrics
	hubVolume
	hubSpeed
	hubBack15
	hubForward30
	hubStop
)

type hubItem struct {
	what hubChoice
	r    image.Rectangle
}

// hubMenuLayout is the card, over all of the column but its top row, and the places on it, which share
// its height whatever their number.
func (r *renderer) hubMenuLayout(c hubControls) (card image.Rectangle, items []hubItem) {
	var what []hubChoice
	add := func(on bool, w ...hubChoice) {
		if on {
			what = append(what, w...)
		}
	}
	add(c.modes.ShuffleShown(), hubShuffle)
	add(c.modes.RepeatShown(), hubRepeat)
	add(c.queue, hubQueue)
	add(c.words, hubLyrics)
	add(true, hubVolume)
	add(c.spoken, hubSpeed)
	add(c.seek, hubBack15, hubForward30)
	add(true, hubStop)

	_, details := r.hubMusicLayout()
	const across = 3
	rows := (len(what) + across - 1) / across
	pad := r.s(14)
	card = image.Rect(details.Min.X, details.Min.Y+r.s(58), details.Max.X, details.Max.Y)
	high := (card.Dy() - 2*pad) / rows
	wide := (card.Dx() - 2*pad) / across
	for i, w := range what {
		x, y := card.Min.X+pad+i%across*wide, card.Min.Y+pad+i/across*high
		items = append(items, hubItem{w, image.Rect(x, y, x+wide, y+high)})
	}
	return card, items
}

// hubKept is the ground and the cover on it, kept for as long as the same picture is up: the page is
// drawn every second for its bar, and these are most of its pixels.
type hubKept struct {
	of   *image.RGBA
	logo bool
	base *image.RGBA
	tint color.RGBA
}

// hubLuminance is a color's relative luminance, as contrast is measured by.
func hubLuminance(c color.RGBA) float64 {
	f := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*f(c.R) + 0.7152*f(c.G) + 0.0722*f(c.B)
}

// hubTintFrom is the ground for a picture: its color, going mostly by its more colorful parts, and
// darkened until white reads on it.
func hubTintFrom(img *image.RGBA) color.RGBA {
	if img == nil || img.Rect.Empty() {
		return hubPlain
	}
	const n = 32
	var red, green, blue, sum float64
	for j := range n {
		for i := range n {
			c := img.RGBAAt(img.Rect.Min.X+(2*i+1)*img.Rect.Dx()/(2*n), img.Rect.Min.Y+(2*j+1)*img.Rect.Dy()/(2*n))
			if c.A < 128 {
				continue // a logo's surround
			}
			x, y, z := float64(c.R), float64(c.G), float64(c.B)
			w := 0.05 + (max(x, y, z)-min(x, y, z))/255
			red, green, blue, sum = red+x*w, green+y*w, blue+z*w, sum+w
		}
	}
	if sum == 0 {
		return hubPlain
	}
	c := color.RGBA{uint8(red / sum), uint8(green / sum), uint8(blue / sum), 255}
	for hubLuminance(c) > hubTintMost {
		c = mix(c, hubBlack, 0.04)
	}
	return c
}

// hubBase is the page's ground and cover for rd, from what is kept or made now.
func (r *renderer) hubBase(rd home.Radio) *hubKept {
	k := &r.hubKept
	if k.base != nil && k.of == rd.Thumb && k.logo == rd.Logo {
		return k
	}
	*k = hubKept{of: rd.Thumb, logo: rd.Logo, base: image.NewRGBA(image.Rect(0, 0, r.w, r.h)), tint: hubTintFrom(rd.Thumb)}
	foot := mix(k.tint, hubBlack, 0.55)
	for y := range r.h {
		c := image.NewUniform(mix(k.tint, foot, float64(y)/float64(r.h)))
		draw.Draw(k.base, image.Rect(0, y, r.w, y+1), c, image.Point{}, draw.Src)
	}
	cover, _ := r.hubMusicLayout()
	real := r.dst
	defer func() { r.dst = real }()
	rad := r.s(18)
	art := rd.Thumb
	if art == nil || art.Bounds().Size() != cover.Size() {
		r.dst = k.base
		r.roundRect(cover, rad, mix(k.tint, hubWhite, 0.16))
		r.iconIn(cover, "music-note", 120, mix(k.tint, hubWhite, 0.78))
		return k
	}
	if rd.Logo {
		r.dst = k.base
		r.roundRect(cover, rad, mix(k.tint, hubWhite, 0.16))
	}
	mask := image.NewRGBA(image.Rect(0, 0, cover.Dx(), cover.Dy()))
	r.dst = mask
	r.roundRect(mask.Rect, rad, hubWhite)
	draw.DrawMask(k.base, cover, art, art.Bounds().Min, mask, image.Point{}, draw.Over)
	return k
}

// hubMenuFill is what the "more" card and the volume slider are made of over a ground of tint.
func hubMenuFill(tint color.RGBA) color.RGBA { return mix(tint, hubBlack, 0.35) }

// hubCircle fills the circle in b.
func (r *renderer) hubCircle(b image.Rectangle, c color.Color) {
	r.fillShape(b, c, func(z *vector.Rasterizer, w, h float32) {
		const k = 0.5522848 // a quarter circle as one cubic
		x, y := w/2, h/2
		z.MoveTo(x, 0)
		z.CubeTo(x+x*k, 0, w, y-y*k, w, y)
		z.CubeTo(w, y+y*k, x+x*k, h, x, h)
		z.CubeTo(x-x*k, h, 0, y+y*k, 0, y)
		z.CubeTo(0, y-y*k, x-x*k, 0, x, 0)
	})
}

func (r *renderer) hubNowPlaying(s scene) {
	kept := r.hubBase(s.radio)
	draw.Draw(r.dst, r.dst.Rect, kept.base, image.Point{}, draw.Src)
	tint := kept.tint
	quiet, raised := mix(tint, hubWhite, 0.78), mix(tint, hubWhite, 0.18)

	r.hubTopRow(s, tint)
	_, details := r.hubMusicLayout()
	switch {
	case s.hubMenu: // the card is over them, but for its round corners
	case s.hubWords:
		r.hubLyricsPage(s, tint)
	default:
		r.hubSong(s, quiet)
	}
	if p := s.musicPosition; p.Dur > 0 && !s.hubWords {
		y, elapsed := r.hubBarY(), p.Now(s.now)
		r.seekBar(s.musicSeek, details.Min.X, details.Max.X, y, elapsed, p.Dur, mix(tint, hubWhite, 0.28), hubWhite)
		total := musicTime(p.Dur)
		r.text(r.micro, musicTime(s.musicSeek.at(elapsed)), details.Min.X, y+r.s(28), quiet)
		r.text(r.micro, total, details.Max.X-r.width(r.micro, total), y+r.s(28), quiet)
	}

	star, back, play, next, more := r.hubRow()
	button := func(b image.Rectangle, icon string, size int, fill, ink color.RGBA) {
		r.hubCircle(b, r.pressFill(b, fill, ink))
		r.iconIn(b, icon, size, ink)
	}
	starIcon, starInk := "star-outline", hubWhite
	if s.faved {
		starIcon, starInk = "star", hubStar
	}
	toggle := "play"
	if s.playing && !s.paused {
		toggle = "pause"
	}
	backIcon, nextIcon := skipIcons(s.spoken)
	button(star, starIcon, 32, raised, starInk)
	button(back, backIcon, 42, raised, hubWhite)
	button(play, toggle, 56, hubWhite, mix(tint, hubBlack, 0.3))
	button(next, nextIcon, 42, raised, hubWhite)
	button(more, "dots-horizontal", 32, raised, hubWhite)

	if s.hubMenu {
		// Its bar is under the card, or beside it: a finger there puts the card away.
		r.seekBars.begin()
		r.hubMenuCard(s, tint)
	}
}

// hubTopRow is where the music comes from, or the soonest timer while one runs, then the time and the
// Library button.
func (r *renderer) hubTopRow(s scene, tint color.RGBA) {
	_, details := r.hubMusicLayout()
	mid := details.Min.Y + r.s(22)
	base := func(h int) int { return mid + h/2 }
	quiet, chip := mix(tint, hubWhite, 0.78), mix(tint, hubWhite, 0.16)

	right := details.Max.X
	if b := r.hubLibrary(s.libraryWord); !b.Empty() {
		fill := mix(tint, hubWhite, 0.18)
		r.roundFill(b, float64(b.Dy())/2, r.pressFill(b, fill, hubWhite), r.pressFill(b, fill, hubWhite))
		r.mdiIcon("bookshelf", b.Min.X+r.s(14), mid-r.s(12), 24, hubWhite)
		x := b.Min.X + r.s(14) + r.s(24) + r.s(7)
		r.text(r.micro, r.clipTo(r.micro, s.libraryWord, b.Max.X-r.s(10)-x), x, base(capHeight(r.micro)), hubWhite)
		right = b.Min.X - r.s(14)
	}
	clock := clockText(s.now)
	right -= r.width(r.tiny, clock)
	r.text(r.tiny, clock, right, base(capHeight(r.tiny)), quiet)
	right -= r.s(14)

	icon, word, timed := "music-note", s.radio.Now, false
	if word == "" {
		word = s.radio.Chosen
	}
	if radioStarting(s.radio) != "" {
		word = tr("ui_starting")
	} else if word == "" || s.radio.Title == "" {
		word = tr("now_playing") // the source is the headline
	}
	if s.hubWords && s.radio.Title != "" {
		word = s.radio.Title // its name is under the words
	}
	if run := nowPlayingTimers(s); len(run) > 0 {
		icon, word, timed = "timer-outline", timer.LeftText(run[0].Left), true
		if len(run) > 1 {
			word += fmt.Sprintf("  +%d", len(run)-1)
		}
	}
	x := details.Min.X
	room := right - x - r.s(12) - r.s(20) - r.s(6) - r.s(13)
	if room < r.s(30) {
		return
	}
	word = r.clipTo(r.micro, word, room)
	b := image.Rect(x, mid-r.s(18), x+r.s(12)+r.s(20)+r.s(6)+r.width(r.micro, word)+r.s(13), mid+r.s(18))
	r.roundFill(b, float64(b.Dy())/2, chip, chip)
	r.mdiIcon(icon, x+r.s(12), mid-r.s(10), 20, hubWhite)
	r.text(r.micro, word, x+r.s(38), base(capHeight(r.micro)), hubWhite)
	if timed {
		r.setTimersAt(b.Inset(-r.s(8)))
	}
}

// hubSong is the song, who plays it, and the album.
// Larger text takes the album off, and then the title's second line, before it reaches the bar.
func (r *renderer) hubSong(s scene, quiet color.RGBA) {
	_, details := r.hubMusicLayout()
	x, width := details.Min.X, details.Dx()
	rd := s.radio
	title, artist, last := rd.Title, rd.Artist, rd.Album
	if title == "" {
		title, last = rd.Now, ""
		if title == "" {
			title = rd.Chosen
		}
		if title == "" {
			title = tr("music")
		}
	}
	if rd.Stand && artist == rd.Album {
		last = "" // the album is the byline already
	}
	starting := radioStarting(rd)
	if starting != "" {
		title, artist, last = starting, "", ""
	}

	floor := r.hubBarY() - r.s(seekReach)
	if s.musicPosition.Dur <= 0 {
		_, _, play, _, _ := r.hubRow()
		floor = play.Min.Y - r.s(12)
	}
	top := details.Min.Y + r.s(44) + r.s(14)
	titleStep, artistStep, lastStep := r.title.Metrics().Height.Ceil(), r.small.Metrics().Height.Ceil(), r.tiny.Metrics().Height.Ceil()
	titleStep = max(titleStep, r.s(50))
	lines := r.wrap(r.title, title, width)
	if len(lines) > 2 {
		lines = []string{lines[0], lines[1] + " " + lines[2]}
	}
	high := func() int {
		h := len(lines) * titleStep
		if artist != "" {
			h += artistStep
		}
		if last != "" {
			h += lastStep
		}
		return h
	}
	if high() > floor-top {
		last = ""
	}
	if high() > floor-top && len(lines) > 1 {
		lines = []string{title}
	}
	y := top + max(floor-top-high(), 0)/2
	for _, line := range lines {
		r.text(r.title, r.clipTo(r.title, line, width), x, y+r.title.Metrics().Ascent.Ceil(), hubWhite)
		y += titleStep
	}
	if artist != "" {
		r.text(r.small, r.clipTo(r.small, artist, width), x, y+r.small.Metrics().Ascent.Ceil(), hubWhite)
		y += artistStep
	}
	if last != "" {
		r.text(r.tiny, r.clipTo(r.tiny, last, width), x, y+r.tiny.Metrics().Ascent.Ceil(), quiet)
	}
}

// hubWordsRect is where the words are, between the column's top row and its buttons.
func (r *renderer) hubWordsRect() image.Rectangle {
	_, details := r.hubMusicLayout()
	_, _, play, _, _ := r.hubRow()
	return image.Rect(details.Min.X, details.Min.Y+r.s(44)+r.s(14), details.Max.X, play.Min.Y-r.s(8))
}

// hubLyricsPage is the song's words, the line being sung white and the ones round it dim, or why there
// are none. The line before stays above the one sung for as long as there is room for it.
func (r *renderer) hubLyricsPage(s scene, tint color.RGBA) {
	b, w := r.hubWordsRect(), s.words
	face := r.small
	step, gap := face.Metrics().Height.Ceil(), r.s(8)
	dim := mix(tint, hubWhite, 0.62)
	if w.State != home.WordsShown {
		lines := r.wrap(face, hubWordsWhy(w.State), b.Dx())
		y := b.Min.Y + max(b.Dy()-len(lines)*step, 0)/2
		for _, line := range lines {
			if y+step > b.Max.Y {
				break
			}
			r.text(face, r.clipTo(face, line, b.Dx()), b.Min.X, y+face.Metrics().Ascent.Ceil(), dim)
			y += step
		}
		return
	}
	said := func(i int) []string {
		if t := w.Lines[i].Text; t != "" {
			return r.wrap(face, t, b.Dx())
		}
		if i == w.At {
			return []string{"· · ·"} // the music alone
		}
		return nil
	}
	high := func(lines []string) int { return len(lines)*step + gap }
	y := b.Min.Y
	first := max(w.At, 0)
	for i := first - 1; i >= 0; i-- {
		if before := said(i); before != nil {
			if high(before)+high(said(first)) <= b.Dy()*2/3 {
				first = i
			}
			break
		}
	}
	for i := first; i < len(w.Lines); i++ {
		lines, ink := said(i), dim
		if i == w.At {
			ink = hubWhite
		}
		if lines == nil {
			continue
		}
		// A line is shown whole, but for one being sung that is longer than all the room there is.
		if i != w.At && y+len(lines)*step > b.Max.Y {
			return
		}
		for _, line := range lines {
			if y+step > b.Max.Y {
				return
			}
			r.text(face, r.clipTo(face, line, b.Dx()), b.Min.X, y+face.Metrics().Ascent.Ceil(), ink)
			y += step
		}
		y += gap
	}
}

// hubWordsWhy says why there are no words.
func hubWordsWhy(s home.WordsState) string {
	switch s {
	case home.WordsNoPlace:
		return tr("lyrics_no_place")
	case home.WordsLooking:
		return tr("lyrics_looking")
	case home.WordsFailed:
		return tr("lyrics_failed")
	}
	return tr("lyrics_none")
}

// hubMenuCard draws the "more" card.
func (r *renderer) hubMenuCard(s scene, tint color.RGBA) {
	c := s.hubControls()
	card, items := r.hubMenuLayout(c)
	fill := hubMenuFill(tint)
	r.roundFill(card, float64(r.s(22)), fill, fill)
	r.roundStroke(card, float64(r.s(22)), r.sk(), mix(tint, hubWhite, 0.30))
	on := mix(tint, hubWhite, 0.30)
	for _, it := range items {
		icon, word, lit, one := "", "", false, false
		switch it.what {
		case hubShuffle:
			icon, word, lit = "shuffle-variant", libWord(libWordShuffle), c.modes.Shuffle
		case hubRepeat:
			icon, word = "repeat", tr("repeat")
			lit, one = c.modes.Repeat != home.RepeatOff && c.modes.Repeat != "", c.modes.Repeat == home.RepeatOne
		case hubQueue:
			icon, word = "playlist-play", libWord(libQueue)
		case hubLyrics:
			icon, word, lit = "script-text-outline", tr("lyrics"), s.hubWords
		case hubVolume:
			icon, word = "volume-high", tr("volume")
		case hubSpeed:
			word = c.speed
		case hubBack15:
			icon = "rewind-15"
		case hubForward30:
			icon = "fast-forward-30"
		case hubStop:
			icon, word = "stop", musicEndWord()
		}
		cell := it.r.Inset(r.s(4))
		if ground := fill; lit || r.pressed(cell) {
			if lit {
				ground = on
			}
			ground = r.pressFill(cell, ground, hubWhite)
			r.roundFill(cell, float64(r.s(14)), ground, ground)
		}
		switch {
		case icon == "":
			face := r.faces().button
			r.text(face, word, cell.Min.X+(cell.Dx()-r.width(face, word))/2, (cell.Min.Y+cell.Max.Y+capHeight(face))/2, hubWhite)
		case word == "":
			r.iconIn(cell, icon, 40, hubWhite)
		default:
			top := (cell.Min.Y + cell.Max.Y - r.s(72)) / 2
			r.iconIn(image.Rect(cell.Min.X, top, cell.Max.X, top+r.s(42)), icon, 36, hubWhite)
			word = r.clipTo(r.micro, word, cell.Dx()-r.s(8))
			r.text(r.micro, word, cell.Min.X+(cell.Dx()-r.width(r.micro, word))/2, top+r.s(66), hubWhite)
		}
		if one {
			r.text(r.micro, "1", (cell.Min.X+cell.Max.X)/2+r.s(20), (cell.Min.Y+cell.Max.Y)/2-r.s(20), hubWhite)
		}
	}
}
