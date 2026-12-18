package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

// The app comes back as it was left: on the page shown last in each space,
// in the same order and layout, the sidebar as it was. This is kept apart
// from the library, which is the user's (and the MCP server's) to change.

type uiState struct {
	Nav     map[string]string `json:"nav,omitempty"` // by space
	Sort    string            `json:"sort,omitempty"`
	Layout  int               `json:"layout"`
	Sidebar bool              `json:"sidebar"`
	Theme   string            `json:"theme,omitempty"`
	Open    []string          `json:"open,omitempty"`
	// Closed are the playlists folded on the Téléchargées page.
	Closed []string `json:"closedDownloads,omitempty"`
}

func (a *app) statePath() string { return filepath.Join(filepath.Dir(a.path), "state.json") }

// loadState sets the signals to what was saved, where it still makes sense.
func (a *app) loadState() {
	data, err := os.ReadFile(a.statePath())
	if err != nil {
		return
	}
	var st uiState
	if json.Unmarshal(data, &st) != nil {
		return
	}
	a.navs = st.Nav
	if slices.ContainsFunc(sortLabels, func(o struct{ id, label string }) bool { return o.id == st.Sort }) {
		a.sortBy.Set(st.Sort)
	}
	if st.Layout >= layoutCards && st.Layout <= layoutList {
		a.layout.Set(st.Layout)
	}
	a.sidebar.Set(st.Sidebar)
	if st.Theme == "light" || st.Theme == "dark" {
		a.theme.Set(st.Theme)
	}
	a.open.Replace(st.Open...)
	a.dlClosed.Replace(st.Closed...)
	a.nav.Set(a.validNav(st.Nav[a.lib.Active]))
}

// validNav is nav if the space shown still has what it shows, else all.
func (a *app) validNav(nav string) string {
	sp := a.sp()
	switch {
	case sp == nil, nav == "":
		return navAll
	case nav == navHome, nav == navAll, nav == navRecent, nav == navPinned, nav == navDone, nav == navUnsorted, nav == navCourses, nav == navPrograms, nav == navDownloads:
		return nav
	case strings.HasPrefix(nav, "f:"):
		if sp.folder(nav[2:]) != nil {
			return nav
		}
	case strings.HasPrefix(nav, "t:"):
		for _, t := range sp.tags() {
			if t.Name == nav[2:] {
				return nav
			}
		}
	case strings.HasPrefix(nav, "c:"):
		if _, ok := sp.channel(nav[2:]); ok {
			return nav
		}
	}
	return navAll
}

// saveState follows the state, and writes it as it changes.
func (a *app) saveState() {
	ui.Watch(func() string {
		st := uiState{Sort: a.sortBy.Get(), Layout: a.layout.Get(), Sidebar: a.sidebar.Get(), Theme: a.theme.Get(), Open: a.open.Keys()}
		slices.Sort(st.Open)
		st.Closed = a.dlClosed.Keys()
		slices.Sort(st.Closed)
		a.rev.Get()
		st.Nav = map[string]string{}
		for k, v := range a.navs {
			st.Nav[k] = v
		}
		st.Nav[a.lib.Active] = a.nav.Get()
		data, _ := json.MarshalIndent(st, "", "  ")
		return string(data)
	}, func(data, prev string) {
		if prev == "" {
			return
		}
		var st uiState
		if json.Unmarshal([]byte(data), &st) == nil {
			a.navs = st.Nav
		}
		_ = os.MkdirAll(filepath.Dir(a.statePath()), 0o755)
		_ = os.WriteFile(a.statePath(), []byte(data), 0o644)
	})
}
