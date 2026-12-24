package main

import (
	"errors"
	"math"
	"os"
	"time"
)

// Deleting a video once it is finished, when the settings ask for it: only
// a video that played into its end, and only as the player leaves it. What
// waits is kept nowhere: quitting the app, or its crash, keeps the file.

// endRun is how much must have played without a jump, right before the end,
// for a video to be finished, in seconds, or half of a shorter one: going
// to the end is not playing to it.
const endRun = 3

// endWatch counts what played since the last jump.
type endWatch struct {
	pos, run float64
	at       time.Time
	known    bool
}

// jump forgets what played: the video goes elsewhere.
func (w *endWatch) jump() { w.run, w.known = 0, false }

// tick hears where the video is. Farther than it can have played since the
// last tick, or back, something else moved it, as Picture in Picture's
// buttons do.
func (w *endWatch) tick(pos float64, now time.Time) {
	if w.known {
		d := pos - w.pos
		if d < 0 || d > now.Sub(w.at).Seconds()*fastRate+1 {
			w.run = 0
		} else {
			w.run += d
		}
	}
	w.pos, w.at, w.known = pos, now, true
}

// played tells whether a video at its end got there by playing.
func (w *endWatch) played(dur float64) bool { return w.run >= math.Min(endRun, dur/2) }

// trashPlayed puts a finished video in the Trash, which the player just
// left, and says so, or why it could not.
func (a *app) trashPlayed(p *player) {
	a.aheadTried[p.id] = true // downloading ahead does not bring it back
	a.trash(1, func() ([]trashedVideo, error) { return trashFinished(p.id, p.path) })
}

// trashFinished puts one video in the Trash, if ytpl's index still has it
// at the path that was played. The folder it was in stays, even empty.
func trashFinished(id, path string) ([]trashedVideo, error) {
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return nil, nil // deleted meanwhile
	}
	videos, err := moveToTrash([]string{id}, func(v localVideo) error {
		if v.Path != path {
			return errors.New("ytpl a changé le fichier de cette vidéo")
		}
		if st, err := os.Lstat(path); err != nil {
			return err
		} else if !st.Mode().IsRegular() {
			return errors.New("ce n'est pas un fichier")
		}
		return nil
	}, func(string) {})
	if err == nil && len(videos) == 0 {
		err = errors.New("elle n'est pas dans les téléchargements de ytpl")
	}
	return videos, err
}
