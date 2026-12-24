package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Playing a downloaded video in the app's player: it starts where the
// user stopped, and the video is checked once most of it was played. When
// the player cannot play it, the Mac's player does.

const (
	// watchedShare is how much of a video must be played for it to be
	// checked.
	watchedShare = 0.9
	// keepEvery is how often the position is written while a video plays.
	keepEvery = 5 * time.Second
)

// playLocal plays a downloaded video in the app's player, or in the
// Mac's when it cannot.
func (a *app) playLocal(videoID, path string) {
	if focusPlayer(path) {
		return
	}
	title := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if v, ok := a.local.Peek()[videoID]; ok && v.Title != "" {
		title = v.Title
	}
	checked := false
	var kept time.Time
	err := openPlayer(playerOptions{
		Path:  path,
		Title: title,
		Start: a.positions()[videoID],
		OnTick: func(pos, dur float64) {
			if time.Since(kept) >= keepEvery {
				kept = time.Now()
				a.keepPosition(videoID, pos, dur)
			}
			if !checked && dur > 0 && pos >= dur*watchedShare {
				checked = true
				// Through the window's view, which shows the check; without
				// the window, the library alone changes.
				if a.c != nil && a.win != nil && !a.win.IsDestroyed() {
					a.c.Post(func() { a.markWatched(videoID) })
				} else {
					a.markWatched(videoID)
				}
			}
		},
		OnClose: func(pos, dur float64) { a.keepPosition(videoID, pos, dur) },
		OnFail:  func() { openExternal(path) },
	})
	if err != nil {
		openExternal(path)
	}
}

// markWatched checks a video played to its end, as its check does, in
// the playlist of the space shown that has it, unless it is checked.
func (a *app) markWatched(videoID string) {
	a.sync()
	sp := a.sp()
	if sp == nil {
		return
	}
	itemID := ""
	for _, it := range sp.Items {
		t := sp.Tracks[it.ID]
		if t == nil || !t.hasVideo(videoID) {
			continue
		}
		if itemID == "" || it.YTID == a.local.Peek()[videoID].Playlist {
			itemID = it.ID
		}
	}
	if itemID == "" || sp.checked(itemID, videoID) {
		return
	}
	a.toggleWatched(itemID, videoID)
}

func (t *Track) hasVideo(id string) bool {
	for _, v := range t.Videos {
		if v.ID == id {
			return true
		}
	}
	return false
}

// positionsPath keeps where each video was left, by YouTube ID, in
// seconds, next to the library.
func (a *app) positionsPath() string { return filepath.Join(filepath.Dir(a.path), "positions.json") }

func (a *app) positions() map[string]float64 {
	m := map[string]float64{}
	if data, err := os.ReadFile(a.positionsPath()); err == nil {
		_ = json.Unmarshal(data, &m)
	}
	return m
}

// keepPosition writes where a video is; near its start or its end, the
// video starts over next time.
func (a *app) keepPosition(videoID string, pos, dur float64) {
	m := a.positions()
	if pos < 5 || dur > 0 && (pos >= dur*0.95 || dur-pos < 10) {
		if _, ok := m[videoID]; !ok {
			return
		}
		delete(m, videoID)
	} else {
		pos = math.Round(pos*10) / 10
		if m[videoID] == pos {
			return
		}
		m[videoID] = pos
	}
	data, _ := json.MarshalIndent(m, "", "  ")
	_ = os.MkdirAll(filepath.Dir(a.positionsPath()), 0o755)
	_ = os.WriteFile(a.positionsPath(), data, 0o644)
}
