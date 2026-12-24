package main

import "github.com/egoist/mygo"

// The click that brings a window to the front reaches what is under it too.
// On the video it would pause it, when the user only comes back to it.

// firstClick tells such a click from the others by its time, which is not
// after that of the window's coming to the front. Times are in seconds
// since the Mac started, as its events have them.
type firstClick struct {
	frontAt float64
	skipped int // the clicks of a row, for a double one, that came before
}

// front notes that a window of the player's came to the front.
func (f *firstClick) front(now float64) { f.frontAt = now }

// count tells which click of a row a press is, 1 for the first, or 0 for
// the one that brings its window to the front, which does nothing else.
func (f *firstClick) count(clicks int, inFront bool, at float64) int {
	if !inFront || at <= f.frontAt {
		f.skipped = clicks
		return 0
	}
	if clicks <= f.skipped {
		f.skipped = 0 // another row
	}
	return clicks - f.skipped
}

// watchFront follows a window the video plays in.
func (a *app) watchFront(w *mygo.Window) {
	w.OnFocus(func() { a.firstClick.front(uptime()) })
}

// pressVideo is a press on the video: it plays or pauses it, two take the
// screen.
func (a *app) pressVideo(p *player, clicks int, inFront bool, at float64) {
	n := a.firstClick.count(clicks, inFront, at)
	if n == 0 {
		return
	}
	p.toggle()
	if n == 2 {
		a.fullScreen()
	}
}
