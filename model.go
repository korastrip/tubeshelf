package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Library is everything the app keeps: spaces, each with its folders and
// its playlists.
type Library struct {
	Spaces []*Space `json:"spaces"`
	Active string   `json:"active"`
}

// Space is a world of its own, as Craft's: its folders and its items, apart
// from other spaces' (Musique, Apprendre, Boulot…).
type Space struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Emoji   string    `json:"emoji"`
	Color   int       `json:"color"`
	Folders []*Folder `json:"folders"`
	Items   []*Item   `json:"items"`
	// Tags are the tags made by hand, which show even before a playlist
	// has them.
	Tags []string `json:"tags,omitempty"`
	// Tracks are the videos of the playlists followed, by item.
	Tracks map[string]*Track `json:"tracks,omitempty"`
}

// Folder holds items, and folders when Parent names it.
type Folder struct {
	ID      string    `json:"id"`
	Parent  string    `json:"parent,omitempty"`
	Name    string    `json:"name"`
	Color   int       `json:"color"`
	Emoji   string    `json:"emoji,omitempty"`
	Order   float64   `json:"order"`
	Created time.Time `json:"created"`
}

// Item is a playlist or a video kept in a space. It is a plain value the
// views copy: a cell shows a copy and is made anew as it changes.
type Item struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	YTID       string    `json:"ytid"`
	Title      string    `json:"title"`
	OwnTitle   bool      `json:"ownTitle,omitempty"` // renamed by the user: fetching keeps it
	Channel    string    `json:"channel"`
	ChannelURL string    `json:"channelUrl"`
	Avatar     string    `json:"avatar"`
	Thumb      string    `json:"thumb"`
	Count      int       `json:"count"`
	Folder     string    `json:"folder,omitempty"`
	Tags       string    `json:"tags,omitempty"` // comma separated: a slice would make Item incomparable
	Pinned     bool      `json:"pinned,omitempty"`
	Done       bool      `json:"done,omitempty"` // watched to the end
	DoneAt     time.Time `json:"doneAt,omitzero"`
	PinnedAt   time.Time `json:"pinnedAt,omitzero"`
	Added      time.Time `json:"added"`
	Order      float64   `json:"order"`
	Remind     Reminder  `json:"remind,omitzero"`
	Loading    bool      `json:"loading,omitempty"`
	Err        string    `json:"err,omitempty"`
}

// URL is the item's page on YouTube or Coursera. For Coursera, YTID is
// the course's or the program's slug.
func (it Item) URL() string { return Ref{it.Kind, it.YTID}.URL() }

// OpenURL is where opening the item goes: a course opens on its home, which
// Coursera sends to its description to one not enrolled.
func (it Item) OpenURL() string {
	if it.Kind == KindCourse {
		return it.URL() + "/home/welcome"
	}
	return it.URL()
}

// DisplayTitle is the title, or what stands for it until it comes.
func (it Item) DisplayTitle() string {
	if it.Title != "" {
		return it.Title
	}
	switch {
	case it.Kind == KindVideo:
		return "Vidéo " + it.YTID
	case it.Kind == KindCourse:
		return "Cours " + it.YTID
	case isProgram(it.Kind):
		return "Certificat " + it.YTID
	}
	return "Playlist " + it.YTID
}

func newID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Folder colors, as the folder icons and the cards' rims show them.
var folderColors = []string{"#8b8b8b", "#ef4444", "#f97316", "#eab308", "#22c55e", "#14b8a6", "#3b82f6", "#8b5cf6", "#ec4899"}
var folderColorNames = []string{"Gris", "Rouge", "Orange", "Jaune", "Vert", "Turquoise", "Bleu", "Violet", "Rose"}

func defaultLibrary() *Library {
	now := time.Now()
	sp := &Space{ID: newID(), Name: "Mon space", Color: 7}
	for i, f := range []struct {
		name  string
		color int
	}{{"Musique", 8}, {"Apprendre", 6}, {"Gaming", 4}, {"Cuisine", 2}} {
		sp.Folders = append(sp.Folders, &Folder{ID: newID(), Name: f.name, Color: f.color, Order: float64(i), Created: now})
	}
	return &Library{Spaces: []*Space{sp}, Active: sp.ID}
}

// libraryPath is where the library is saved.
func libraryPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "TubeShelf", "library.json")
}

func loadLibrary(path string) *Library {
	data, err := os.ReadFile(path)
	if err != nil {
		return defaultLibrary()
	}
	var lib Library
	if json.Unmarshal(data, &lib) != nil || len(lib.Spaces) == 0 {
		return defaultLibrary()
	}
	if lib.space(lib.Active) == nil {
		lib.Active = lib.Spaces[0].ID
	}
	// Folders and spaces have no emoji any more: their color tells them
	// apart.
	for _, sp := range lib.Spaces {
		sp.Emoji = ""
		for _, f := range sp.Folders {
			f.Emoji = ""
		}
	}
	return &lib
}

func (l *Library) save(path string) error {
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// clone copies the library deeply, for undo.
func (l *Library) clone() *Library {
	data, _ := json.Marshal(l)
	var c Library
	json.Unmarshal(data, &c)
	return &c
}

func (l *Library) space(id string) *Space {
	for _, s := range l.Spaces {
		if s.ID == id {
			return s
		}
	}
	return nil
}

func (s *Space) folder(id string) *Folder {
	for _, f := range s.Folders {
		if f.ID == id {
			return f
		}
	}
	return nil
}

func (s *Space) item(id string) *Item {
	for _, it := range s.Items {
		if it.ID == id {
			return it
		}
	}
	return nil
}

// children returns the folders in parent ("" for the top), in order.
func (s *Space) children(parent string) []Folder {
	var out []Folder
	for _, f := range s.Folders {
		if f.Parent == parent {
			out = append(out, *f)
		}
	}
	slices.SortStableFunc(out, func(a, b Folder) int {
		if a.Order != b.Order {
			if a.Order < b.Order {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

// descendants returns id and every folder inside it.
func (s *Space) descendants(id string) map[string]bool {
	out := map[string]bool{id: true}
	for changed := true; changed; {
		changed = false
		for _, f := range s.Folders {
			if f.Parent != "" && out[f.Parent] && !out[f.ID] {
				out[f.ID] = true
				changed = true
			}
		}
	}
	return out
}

// path returns the folders from the top down to id.
func (s *Space) path(id string) []Folder {
	var out []Folder
	for f := s.folder(id); f != nil; f = s.folder(f.Parent) {
		out = append([]Folder{*f}, out...)
		if len(out) > 64 {
			break
		}
	}
	return out
}

// count returns how many items are in folder id and the folders inside it.
func (s *Space) count(id string) int {
	in := s.descendants(id)
	n := 0
	for _, it := range s.Items {
		if in[it.Folder] {
			n++
		}
	}
	return n
}

// deleteFolder deletes a folder and those inside it; their items go back
// to the folder's parent, or to Unsorted.
func (s *Space) deleteFolder(id string) {
	f := s.folder(id)
	if f == nil {
		return
	}
	gone := s.descendants(id)
	for _, it := range s.Items {
		if gone[it.Folder] {
			it.Folder = f.Parent
		}
	}
	s.Folders = slices.DeleteFunc(s.Folders, func(f *Folder) bool { return gone[f.ID] })
}

// has tells whether the space already holds the playlist or video.
func (s *Space) has(kind, ytid string) *Item {
	for _, it := range s.Items {
		if it.Kind == kind && it.YTID == ytid {
			return it
		}
	}
	return nil
}

func (s *Space) maxOrder() float64 {
	m := 0.0
	for _, it := range s.Items {
		m = max(m, it.Order)
	}
	return m
}

// TagList returns the item's tags.
func (it Item) TagList() []string { return splitTags(it.Tags) }

func splitTags(s string) []string {
	var out []string
	for _, t := range strings.Split(s, ",") {
		if t = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t), "#")); t != "" && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

func joinTags(tags []string) string { return strings.Join(splitTags(strings.Join(tags, ",")), ",") }

// hasTag tells whether the item has tag, whatever its case.
func (it Item) hasTag(tag string) bool {
	for _, t := range it.TagList() {
		if strings.EqualFold(t, tag) {
			return true
		}
	}
	return false
}

// tags returns every tag of the space's items with how many have it, the
// most used first.
func (s *Space) tags() []TagCount {
	counts := map[string]int{}
	names := map[string]string{}
	for _, it := range s.Items {
		for _, t := range it.TagList() {
			k := strings.ToLower(t)
			counts[k]++
			if names[k] == "" {
				names[k] = t
			}
		}
	}
	for _, t := range s.Tags {
		k := strings.ToLower(t)
		if _, ok := counts[k]; !ok {
			counts[k], names[k] = 0, t
		}
	}
	var out []TagCount
	for k, n := range counts {
		out = append(out, TagCount{names[k], n})
	}
	slices.SortFunc(out, func(a, b TagCount) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

// TagCount is a tag and how many items have it.
// ChannelCount is a channel of the space's playlists: its name, its page
// and avatar, as one of them gives them, and how many it posted.
type ChannelCount struct {
	Name, URL, Avatar string
	Count             int
}

// channels lists the channels of the space's playlists, by name.
func (sp *Space) channels() []ChannelCount {
	by := map[string]*ChannelCount{}
	var out []*ChannelCount
	for _, it := range sp.Items {
		// Coursera's partners are not YouTube channels.
		if it.Channel == "" || isCoursera(it.Kind) {
			continue
		}
		c := by[it.Channel]
		if c == nil {
			c = &ChannelCount{Name: it.Channel}
			by[it.Channel] = c
			out = append(out, c)
		}
		c.Count++
		if c.URL == "" {
			c.URL = it.ChannelURL
		}
		if c.Avatar == "" {
			c.Avatar = it.Avatar
		}
	}
	slices.SortFunc(out, func(x, y *ChannelCount) int { return strings.Compare(fold(x.Name), fold(y.Name)) })
	res := make([]ChannelCount, len(out))
	for i, c := range out {
		res[i] = *c
	}
	return res
}

// channel is the channel of that name, if a playlist has it.
func (sp *Space) channel(name string) (ChannelCount, bool) {
	for _, c := range sp.channels() {
		if c.Name == name {
			return c, true
		}
	}
	return ChannelCount{}, false
}

type TagCount struct {
	Name  string
	Count int
}

// renameTag renames a tag on every item of the space, merging it with to
// if that is a tag already, and tells on how many items.
func (sp *Space) renameTag(from, to string) int {
	is := func(t string) bool { return strings.EqualFold(t, from) }
	for i, t := range sp.Tags {
		if is(t) {
			sp.Tags[i] = to
		}
	}
	sp.Tags = splitTags(strings.Join(sp.Tags, ","))
	n := 0
	for _, it := range sp.Items {
		tags := it.TagList()
		if !slices.ContainsFunc(tags, is) {
			continue
		}
		for i, t := range tags {
			if is(t) {
				tags[i] = to
			}
		}
		it.Tags = joinTags(tags)
		n++
	}
	return n
}

// reorder puts the items of ids, in that order, right before the item
// before, or right after after, or first with neither, in the manual
// order: one order for the whole space, which every folder, tag and the
// pinned keep.
func (sp *Space) reorder(ids []string, before, after string) error {
	if len(ids) == 0 {
		return errors.New("il faut des ids")
	}
	moving := map[string]bool{}
	for _, id := range ids {
		if sp.item(id) == nil {
			return fmt.Errorf("pas de playlist %q", id)
		}
		moving[id] = true
	}
	target := before + after
	if moving[target] {
		return errors.New("une playlist ne se place pas par rapport à elle-même")
	}
	if target != "" && sp.item(target) == nil {
		return fmt.Errorf("pas de playlist %q", target)
	}
	rest := slices.Clone(sp.Items)
	slices.SortStableFunc(rest, func(x, y *Item) int { return cmpFloat(x.Order, y.Order) })
	rest = slices.DeleteFunc(rest, func(it *Item) bool { return moving[it.ID] })
	at := 0
	if target != "" {
		at = slices.IndexFunc(rest, func(it *Item) bool { return it.ID == target })
		if after != "" {
			at++
		}
	}
	var moved []*Item
	for _, id := range ids {
		if it := sp.item(id); !slices.Contains(moved, it) {
			moved = append(moved, it)
		}
	}
	for i, it := range slices.Concat(rest[:at], moved, rest[at:]) {
		it.Order = float64(i)
	}
	return nil
}
