package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// Downloading ahead: the next videos of the home page come to the Mac
// before they are asked for, one at a time, with ytpl as any other. What
// failed waits for the user to try again. It never deletes anything.

// aheadVideo is a video to come, in an item.
type aheadVideo struct {
	Item  Item
	ID    string
	Title string
}

// aheadFail is a video that could not be downloaded, and why.
type aheadFail struct{ ID, Title, Why string }

// comingVideos are the n next videos of a space that can be downloaded:
// the first of each playlist, in the home page's order, then the second
// of each, and so on, so that following one playlist still gives n.
func (sp *Space) comingVideos(n int) []aheadVideo {
	var lists [][]aheadVideo
	for _, x := range sp.upNext(len(sp.Items)) {
		if !isYouTube(x.Item.Kind) {
			continue
		}
		var l []aheadVideo
		for _, v := range sp.Tracks[x.Item.ID].Videos {
			if len(l) == n {
				break
			}
			if !sp.checked(x.Item.ID, v.ID) {
				l = append(l, aheadVideo{x.Item, v.ID, v.Title})
			}
		}
		lists = append(lists, l)
	}
	var out []aheadVideo
	for rank := range n {
		for _, l := range lists {
			if rank < len(l) && len(out) < n && !slices.ContainsFunc(out, func(v aheadVideo) bool { return v.ID == l[rank].ID }) {
				out = append(out, l[rank])
			}
		}
	}
	return out
}

// nextAhead is the first video to download among those to come. Those
// tried count among the n: a failure does not have it try them all.
func (sp *Space) nextAhead(n int, local map[string]localVideo, tried map[string]bool) (aheadVideo, bool) {
	for _, v := range sp.comingVideos(n) {
		if _, ok := local[v.ID]; !ok && !tried[v.ID] {
			return v, true
		}
	}
	return aheadVideo{}, false
}

// downloadAhead starts the next download when the settings ask for it and
// none runs, whoever started it.
func (a *app) downloadAhead() {
	st := a.settings.Peek()
	if !st.Ahead || a.downloading.PeekLen() > 0 {
		return
	}
	a.freshen()
	a.refreshActive()
	if len(a.active.Peek()) > 0 {
		return
	}
	v, ok := a.sp().nextAhead(st.AheadCount, a.local.Peek(), a.aheadTried)
	if !ok {
		return
	}
	a.aheadTried[v.ID] = true
	fail := func(why string) {
		a.aheadFails.Update(func(l []aheadFail) []aheadFail { return append(slices.Clone(l), aheadFail{v.ID, v.Title, why}) })
		a.notify("alert", "Téléchargement d'avance raté : "+why, "Réglages", func() { a.openSettingsAt(tabAhead) })
	}
	cmd, err := ytplCommand(v.Item, []string{v.ID})
	if err == nil {
		err = a.runYtpl(cmd, v.ID, v.Title, func(_, why string) {
			if why != "" {
				fail(why)
			}
		})
	}
	if err != nil {
		fail(err.Error())
	}
}

// aheadTick is how often a download ahead may start.
const aheadTick = time.Second

func (a *app) runAhead() {
	for {
		time.Sleep(aheadTick)
		mygo.RunOnMain(a.downloadAhead)
	}
}

// retryAhead forgets the failures, for the next tick to try again.
func (a *app) retryAhead() {
	for _, f := range a.aheadFails.Peek() {
		delete(a.aheadTried, f.ID)
	}
	a.aheadFails.Set(nil)
}

// downloadsDir is the folder ytpl downloads to, as its config says.
func downloadsDir() string {
	home, _ := os.UserHomeDir()
	var cfg struct {
		Out string `json:"out"`
	}
	if data, err := os.ReadFile(filepath.Join(filepath.Dir(ytplIndexPath()), "config.json")); err == nil {
		_ = json.Unmarshal(data, &cfg)
	}
	switch {
	case cfg.Out == "":
		return filepath.Join(home, "Movies")
	case cfg.Out == "~" || strings.HasPrefix(cfg.Out, "~/"):
		return filepath.Join(home, cfg.Out[1:])
	}
	return cfg.Out
}

// shortPath is a path with ~ for the user's folder.
func shortPath(path string) string {
	home, _ := os.UserHomeDir()
	if rest, ok := strings.CutPrefix(path, home); ok && (rest == "" || rest[0] == '/') {
		return "~" + rest
	}
	return path
}
