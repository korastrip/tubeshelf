package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
)

// What playing a video leaves behind: its check, and where it stopped.

// itemOf is the playlist of the space shown that has a video: the one it
// was downloaded from, else the first that has it.
func (a *app) itemOf(videoID string) string {
	sp := a.sp()
	if sp == nil {
		return ""
	}
	itemID := ""
	for _, it := range sp.Items {
		if t := sp.Tracks[it.ID]; t == nil || !t.hasVideo(videoID) {
			continue
		}
		if itemID == "" || it.YTID == a.local.Peek()[videoID].Playlist {
			itemID = it.ID
		}
	}
	return itemID
}

// markWatched checks a video played to its end, as its check does, in the
// playlist it plays from, unless it is checked.
func (a *app) markWatched(spaceID, itemID, videoID string) {
	a.sync()
	if sp := a.lib.space(spaceID); sp == nil || sp.item(itemID) == nil || sp.checked(itemID, videoID) {
		return
	}
	a.toggleIn(spaceID, itemID, videoID)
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
