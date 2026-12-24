package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
)

// Navigation targets of the sidebar; a folder's is "f:" and its ID.
const (
	navHome     = "home"
	navAll      = "all"
	navPinned   = "pinned"
	navUnsorted = "unsorted"
	navRecent   = "recent"
	navDone     = "done"
	// Coursera's courses, and its programs (certificates, specializations).
	navCourses  = "k:course"
	navPrograms = "k:program"
)

// Layouts of the content.
const (
	layoutCards = iota
	layoutGrid
	layoutList
)

// app is the window's state. The library is plain Go, changed on the main
// thread only; rev counts its changes, and what shows it reads rev.
type app struct {
	yt   *YouTube
	cr   *Coursera
	path string
	lib  *Library
	rev  *ui.Signal[int]

	nav      *ui.Signal[string]
	query    *ui.Signal[string]
	sortBy   *ui.Signal[string]
	layout   *ui.Signal[int]
	selected *ui.Signal[string]
	chosen   *ui.Set[string]
	sidebar  *ui.Signal[bool]
	theme    *ui.Signal[string]
	open     *ui.Set[string]   // folders shown open in the sidebar
	navs     map[string]string // the page shown last in each space
	back     []string          // places visited, for ⌘[
	forward  []string

	undo, redo []*Library

	// Dialogs and panels.
	adding     *ui.Signal[bool]
	addText    *ui.Signal[string]
	renaming   *ui.Signal[string] // "item:", "folder:" or "space:" and an ID
	renameText *ui.Signal[string]
	help       *ui.Signal[bool]
	preview    *ui.Signal[string] // the item Space shows
	pal        *command.State     // ⌘K
	movePal    *command.State     // ⇧⌘M

	typing      *ui.Signal[bool] // whether the search field has the focus
	toasts      *ui.Signal[[]toast]
	toastSeq    int
	pendingMove []string // the playlists going into the folder being named
	shownMemo   *ui.Memo[[]Item]
	displayed   *ui.Memo[[]Item]      // shownMemo, in the order a drag would make
	dragIDs     *ui.Signal[[]string]  // the cards dragged over the grid
	dropAt      *ui.Signal[dropSpot]  // where they would go
	gridCols    *ui.Memo[int]         // the grid's columns, for ↑ and ↓
	cards       map[string]ui.Element // the cards shown, to scroll to
	searchEl    ui.Element
	searching   *ui.Signal[bool]
	tagging     *ui.Signal[string] // the item whose tags are edited
	tagText     *ui.Signal[[]string]

	c        *ui.Context
	saved    func(*Library)  // tests count saves; nil saves to path
	lastMod  time.Time       // the library file's time when the app last read or wrote it
	inFlight map[string]bool // items being fetched
	tracking *ui.Set[string] // playlists whose videos are being fetched

	local         *ui.Signal[map[string]localVideo] // videos ytpl downloaded, by YouTube ID
	localMod      time.Time
	active        *ui.Signal[[]dlProgress] // downloads under way, wherever started
	downloading   *ui.Set[string]          // those started here, until ytpl ends
	pendingTitles map[string]string        // their titles, before ytpl tells its progress
	dlClosed      *ui.Set[string]          // playlists folded on the Téléchargées page
	expanded      *ui.Set[string]          // a course's modules and a program's courses shown open

	// The Statistiques and Wrapped windows, while open.
	statsWin, wrappedWin *mygo.Window
	settingsWin          *mygo.Window
	settingsTab          *ui.Signal[int]
	period               *ui.Signal[string] // the Statistiques window's
	win                  *mygo.Window       // the app's window, which closes and opens again

	// Reminders: the item whose reminder the dialog sets, the paces it
	// offers, the one chosen, and its time of the day.
	reminding  *ui.Signal[string]
	paces      []int
	remindPace *ui.Signal[int]
	remindAt   *ui.Signal[time.Time]
	remind     *reminders // nil in tests

	// The Réglages window's: what it could not do, the shortcut the system
	// listens to, the videos tried ahead and those that failed.
	settings    *ui.Signal[settings]
	settingsErr *ui.Signal[string]
	shortcutErr *ui.Signal[string]
	listening   string
	aheadTried  map[string]bool
	aheadFails  *ui.Signal[[]aheadFail]
	noTray      bool // the menu bar has no icon of the app

	// The video being played, what the next takes from it, and whether the
	// player put its window in full screen.
	player     *ui.Signal[*player]
	prefs      playerPrefs
	playerFull bool
	playerWin  *mygo.Window // while the video has a window of its own
	quitting   bool
	firstClick firstClick
	// frontPlayer brings the player's window to the front, opening it with
	// the app in the menu bar alone. Tests replace it.
	frontPlayer func()
}

func newApp(path string) *app {
	a := &app{
		yt:            NewYouTube(),
		cr:            NewCoursera(),
		path:          path,
		lib:           loadLibrary(path),
		rev:           ui.NewSignal(0),
		nav:           ui.NewSignal(navHome),
		query:         ui.NewSignal(""),
		sortBy:        ui.NewSignal("added"),
		layout:        ui.NewSignal(layoutCards),
		selected:      ui.NewSignal(""),
		chosen:        ui.NewSet[string](),
		sidebar:       ui.NewSignal(true),
		theme:         ui.NewSignal(""),
		open:          ui.NewSet[string](),
		tracking:      ui.NewSet[string](),
		local:         ui.NewSignalFunc(localVideos(), nil),
		active:        ui.NewSignalFunc(activeDownloads(), slices.Equal),
		downloading:   ui.NewSet[string](),
		pendingTitles: map[string]string{},
		dlClosed:      ui.NewSet[string](),
		expanded:      ui.NewSet[string](),
		period:        ui.NewSignal(periodMonth),
		adding:        ui.NewSignal(false),
		addText:       ui.NewSignal(""),
		renaming:      ui.NewSignal(""),
		renameText:    ui.NewSignal(""),
		help:          ui.NewSignal(false),
		settingsTab:   ui.NewSignal(tabGeneral),
		preview:       ui.NewSignal(""),
		pal:           command.NewState(),
		movePal:       command.NewState(),
		tagging:       ui.NewSignal(""),
		searching:     ui.NewSignal(false),
		tagText:       ui.NewSignalFunc([]string(nil), slices.Equal),
		reminding:     ui.NewSignal(""),
		remindPace:    ui.NewSignal(0),
		remindAt:      ui.NewSignal(time.Time{}),
		settingsErr:   ui.NewSignal(""),
		shortcutErr:   ui.NewSignal(""),
		aheadTried:    map[string]bool{},
		aheadFails:    ui.NewSignalFunc[[]aheadFail](nil, slices.Equal),
		player:        ui.NewSignal[*player](nil),
		prefs:         newPlayerPrefs(),
	}
	a.settings = ui.NewSignal(loadSettings(a.settingsPath()))
	a.frontPlayer = a.showPlayer
	a.typing = ui.NewSignal(false)
	a.toasts = ui.NewSignalFunc[[]toast](nil, nil)
	a.shownMemo = ui.NewMemoFunc(a.shown, slices.Equal)
	a.initReorder()
	a.inFlight = map[string]bool{}
	a.cards = map[string]ui.Element{}
	a.pal.Placeholder = "Chercher une playlist, un dossier, une action…"
	a.movePal.Placeholder = "Déplacer vers…"
	a.pal.Label, a.movePal.Label = "Rechercher", "Déplacer vers"
	a.pal.EmptyText, a.movePal.EmptyText = "Aucun résultat", "Aucun dossier"
	a.loadState()
	return a
}

// space returns the space shown, following the library's changes.
func (a *app) space() *Space {
	a.rev.Get()
	return a.lib.space(a.lib.Active)
}

// sp returns the space shown, without following it, for handlers.
func (a *app) sp() *Space { return a.lib.space(a.lib.Active) }

// change changes the library and saves it; with undo, ⌘Z takes it back.
func (a *app) change(undo bool, fn func(sp *Space)) {
	a.sync()
	if undo {
		a.undo = append(a.undo, a.lib.clone())
		if len(a.undo) > 100 {
			a.undo = a.undo[1:]
		}
		a.redo = nil
	}
	fn(a.sp())
	a.changed()
}

// changed tells the views and saves.
func (a *app) changed() {
	a.rev.Update(func(n int) int { return n + 1 })
	if a.saved != nil {
		a.saved(a.lib)
		return
	}
	if err := a.lib.save(a.path); err != nil && a.c != nil {
		a.notify("alert", "Impossible d'enregistrer : "+err.Error(), "", nil)
	}
	a.lastMod = modTime(a.path)
}

func modTime(path string) time.Time {
	if st, err := os.Stat(path); err == nil {
		return st.ModTime()
	}
	return time.Time{}
}

// watchFile reloads the library when another program changes it, as the
// MCP server does, every second while the window is open.
func (a *app) watchFile() {
	if a.saved != nil || a.c == nil {
		return
	}
	a.lastMod = modTime(a.path)
	var tick func()
	stop := func() {}
	a.localMod = modTime(ytplIndexPath())
	tick = func() {
		if m := modTime(a.path); !m.IsZero() && !m.Equal(a.lastMod) {
			a.lastMod = m
			a.reload()
		}
		a.refreshLocal(false)
		a.refreshActive()
		stop = a.c.After(time.Second, tick)
	}
	stop = a.c.After(time.Second, tick)
	ui.OnCleanup(func() { stop() })
}

// sync reads the library again if another program, as the MCP server,
// wrote it since the app last did, so that a change never writes over
// theirs.
func (a *app) sync() {
	if a.saved != nil {
		return
	}
	if m := modTime(a.path); !m.IsZero() && !m.Equal(a.lastMod) {
		a.lastMod = m
		a.reload()
	}
}

// reload reads the library again, staying in the space shown.
func (a *app) reload() {
	active := a.lib.Active
	lib := loadLibrary(a.path)
	if lib.space(active) != nil {
		lib.Active = active
	}
	a.lib = lib
	a.fixNav()
	a.fixTagNav()
	a.rev.Update(func(n int) int { return n + 1 })
	if a.windowOpen() {
		a.c.Post(a.fetchMissing)
	}
}

// windowOpen tells whether the app's view is shown; tests have no win.
func (a *app) windowOpen() bool {
	return a.c != nil && (a.win == nil || !a.win.IsDestroyed())
}

// fetchMissing fetches the items whose title never came, or which were
// loading when the app quit.
func (a *app) fetchMissing() {
	for _, sp := range a.lib.Spaces {
		for _, it := range sp.Items {
			// Thumbnails of the first versions were 320 pixels wide.
			if (it.Loading && !a.inFlight[it.ID]) || (it.Title == "" && it.Err == "" && !a.inFlight[it.ID]) || strings.Contains(it.Thumb, "/mqdefault.jpg") && !a.inFlight[it.ID] {
				a.fetch(sp.ID, it.ID)
			}
		}
	}
}

func (a *app) toast(msg string) {
	if a.c != nil {
		a.notify("check", msg, "", nil)
	}
}

func (a *app) undoLast() {
	if len(a.undo) == 0 {
		a.toast("Rien à annuler")
		return
	}
	a.redo = append(a.redo, a.lib.clone())
	a.lib = a.undo[len(a.undo)-1]
	a.undo = a.undo[:len(a.undo)-1]
	a.fixNav()
	a.changed()
}

func (a *app) redoLast() {
	if len(a.redo) == 0 {
		return
	}
	a.undo = append(a.undo, a.lib.clone())
	a.lib = a.redo[len(a.redo)-1]
	a.redo = a.redo[:len(a.redo)-1]
	a.fixNav()
	a.changed()
}

// fixNav leaves a folder that is gone.
func (a *app) fixNav() {
	if id, ok := strings.CutPrefix(a.nav.Peek(), "f:"); ok && a.sp().folder(id) == nil {
		a.nav.Set(navAll)
	}
}

// go_ shows a place of the sidebar, remembering where it was for ⌘[.
func (a *app) goTo(nav string) {
	if cur := a.nav.Peek(); cur != nav {
		a.back = append(a.back, cur)
		a.forward = nil
		a.nav.Set(nav)
	}
	a.query.Set("")
	a.chosen.Clear()
}

func (a *app) goBack() {
	if len(a.back) == 0 {
		return
	}
	a.forward = append(a.forward, a.nav.Peek())
	a.nav.Set(a.back[len(a.back)-1])
	a.back = a.back[:len(a.back)-1]
	a.fixNav()
}

func (a *app) goForward() {
	if len(a.forward) == 0 {
		return
	}
	a.back = append(a.back, a.nav.Peek())
	a.nav.Set(a.forward[len(a.forward)-1])
	a.forward = a.forward[:len(a.forward)-1]
	a.fixNav()
}

// folderNav returns the folder shown, "" for none.
func (a *app) folderNav() string {
	id, _ := strings.CutPrefix(a.nav.Get(), "f:")
	if id == a.nav.Get() {
		return ""
	}
	return id
}

// shown returns the items the content shows, filtered and sorted.
func (a *app) shown() []Item {
	sp := a.space()
	nav := a.nav.Get()
	q := strings.ToLower(strings.TrimSpace(a.query.Get()))
	var out []Item
	for _, it := range sp.Items {
		keep := false
		switch {
		case q != "":
			// A search looks through the whole space.
			hay := strings.ToLower(it.DisplayTitle() + " " + it.Channel + " #" + strings.ReplaceAll(it.Tags, ",", " #"))
			keep = true
			for _, w := range strings.Fields(q) {
				if !strings.Contains(hay, w) {
					keep = false
				}
			}
		case nav == navAll, nav == navRecent:
			keep = true
		case nav == navPinned:
			keep = it.Pinned
		case nav == navDone:
			keep = it.Done
		case nav == navUnsorted:
			keep = it.Folder == ""
		case nav == navCourses:
			keep = it.Kind == KindCourse
		case nav == navPrograms:
			keep = isProgram(it.Kind)
		case strings.HasPrefix(nav, "t:"):
			keep = it.hasTag(nav[2:])
		case strings.HasPrefix(nav, "c:"):
			keep = it.Channel == nav[2:]
		default:
			keep = "f:"+it.Folder == nav
		}
		if keep {
			out = append(out, *it)
		}
	}
	by := a.sortBy.Get()
	if nav == navRecent && q == "" {
		by = "added"
	}
	slices.SortStableFunc(out, func(x, y Item) int {
		if nav == navPinned && x.Pinned != y.Pinned {
			return 0
		}
		switch by {
		case "title":
			return strings.Compare(strings.ToLower(x.DisplayTitle()), strings.ToLower(y.DisplayTitle()))
		case "channel":
			return strings.Compare(strings.ToLower(x.Channel), strings.ToLower(y.Channel))
		case "count":
			return y.Count - x.Count
		case "manual":
			return cmpFloat(x.Order, y.Order)
		}
		return y.Added.Compare(x.Added)
	})
	if nav == navRecent && q == "" && len(out) > 30 {
		out = out[:30]
	}
	return out
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// pinned returns the pinned items, the last pinned last.
func (a *app) pinned() []Item {
	var out []Item
	for _, it := range a.space().Items {
		if it.Pinned {
			out = append(out, *it)
		}
	}
	slices.SortStableFunc(out, func(x, y Item) int { return x.PinnedAt.Compare(y.PinnedAt) })
	return out
}

// targets returns the items an action acts on: those chosen, else the one
// under the keyboard's cursor.
func (a *app) targets() []string {
	if ids := a.chosen.PeekKeys(); len(ids) > 0 {
		return ids
	}
	if id := a.selected.Peek(); id != "" && a.sp().item(id) != nil {
		return []string{id}
	}
	return nil
}

// navTitle is what the header says of the place shown.
func (a *app) navTitle() string {
	if q := strings.TrimSpace(a.query.Get()); q != "" {
		return "Résultats pour « " + q + " »"
	}
	switch nav := a.nav.Get(); nav {
	case navHome:
		return "Accueil"
	case navAll:
		return "Toutes les playlists"
	case navPinned:
		return "Épinglées"
	case navDownloads:
		return "Téléchargées"
	case navUnsorted:
		return "Non triées"
	case navRecent:
		return "Ajoutées récemment"
	case navDone:
		return "Terminées"
	case navCourses:
		return "Cours Coursera"
	case navPrograms:
		return "Certificats Coursera"
	}
	if tag, ok := strings.CutPrefix(a.nav.Get(), "t:"); ok {
		return "#" + tag
	}
	if ch, ok := strings.CutPrefix(a.nav.Get(), "c:"); ok {
		return ch
	}
	if f := a.space().folder(a.folderNav()); f != nil {
		return f.Name
	}
	return ""
}

// ── Adding ──────────────────────────────────────────────────────────────

// addLinks adds the playlists and videos text names to the folder shown,
// and fetches what YouTube says of them. It returns how many it added.
func (a *app) addLinks(text string) int {
	refs := ParseRefs(text)
	if len(refs) == 0 {
		a.toast("Aucun lien YouTube ou Coursera reconnu")
		return 0
	}
	// What is added goes where it is added: in the folder shown, with
	// the tag shown.
	folder := ui.Untrack(a.folderNav)
	tag, _ := strings.CutPrefix(ui.Untrack(a.nav.Get), "t:")
	if !strings.HasPrefix(ui.Untrack(a.nav.Get), "t:") {
		tag = ""
	}
	n := 0
	var fresh []string
	a.change(true, func(sp *Space) {
		order := sp.maxOrder()
		for _, r := range refs {
			if r.Kind == KindChannel {
				a.importChannel(sp.ID, r.ID, folder, tag)
				continue
			}
			if old := sp.has(r.Kind, r.ID); old != nil {
				// Already there: it takes the tag shown all the same.
				if tag != "" && !old.hasTag(tag) {
					old.Tags = joinTags(append(old.TagList(), tag))
					n++
				}
				continue
			}
			order++
			it := &Item{ID: newID(), Kind: r.Kind, YTID: r.ID, Folder: folder, Tags: tag, Added: time.Now(), Order: order, Loading: true}
			sp.Items = append(sp.Items, it)
			fresh = append(fresh, it.ID)
			n++
		}
	})
	for _, id := range fresh {
		a.fetch(a.lib.Active, id)
	}
	switch {
	case n == 1 && len(refs) == 1 && refs[0].Kind == KindCourse:
		a.toast("Cours ajouté")
	case n == 1 && len(refs) == 1 && isProgram(refs[0].Kind):
		a.toast("Certificat ajouté")
	case n == 1:
		a.toast("1 playlist ajoutée")
	case n > 1:
		a.toast(fmt.Sprintf("%d éléments ajoutés", n))
	case !slices.ContainsFunc(refs, func(r Ref) bool { return r.Kind == KindChannel }):
		a.toast("Déjà dans ce space")
	}
	return n
}

// importChannel adds the playlists a channel shows to a folder.
func (a *app) importChannel(spaceID, channel, folder, tag string) {
	if a.c == nil {
		return
	}
	c := a.c
	a.toast("Import des playlists de " + channel + "…")
	go func() {
		ids, err := a.yt.ChannelPlaylists(context.Background(), channel)
		c.Post(func() {
			if err != nil {
				a.notify("alert", "Import impossible : "+err.Error(), "", nil)
				return
			}
			sp := a.lib.space(spaceID)
			if sp == nil {
				return
			}
			var fresh []string
			order := sp.maxOrder()
			for _, id := range ids {
				if sp.has(KindPlaylist, id) != nil {
					continue
				}
				order++
				it := &Item{ID: newID(), Kind: KindPlaylist, YTID: id, Folder: folder, Tags: tag, Added: time.Now(), Order: order, Loading: true}
				sp.Items = append(sp.Items, it)
				fresh = append(fresh, it.ID)
			}
			a.changed()
			for _, id := range fresh {
				a.fetch(spaceID, id)
			}
			a.notify("playlist", fmt.Sprintf("%d playlists importées de %s", len(fresh), channel), "", nil)
		})
	}()
}

// fetch asks YouTube for an item's title, thumbnail and channel, off the
// main thread.
func (a *app) fetch(spaceID, itemID string) {
	sp := a.lib.space(spaceID)
	if sp == nil || a.c == nil {
		return
	}
	it := sp.item(itemID)
	if it == nil {
		return
	}
	if !it.Loading {
		it.Loading = true
		a.changed()
	}
	ref := Ref{it.Kind, it.YTID}
	c := a.c
	a.inFlight[itemID] = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		m, err := fetchRef(ctx, a.yt, a.cr, ref)
		c.Post(func() { a.fetched(spaceID, itemID, m, err) })
	}()
}

// fetched writes what YouTube said of an item.
func (a *app) fetched(spaceID, itemID string, m Meta, err error) {
	delete(a.inFlight, itemID)
	a.sync()
	sp := a.lib.space(spaceID)
	if sp == nil {
		return
	}
	it := sp.item(itemID)
	if it == nil {
		return
	}
	it.Loading = false
	if err != nil {
		switch {
		case errors.Is(err, ErrUnavailable) && isCoursera(it.Kind):
			it.Err = "Introuvable sur Coursera"
		case errors.Is(err, ErrUnavailable):
			it.Err = "Playlist privée ou introuvable"
		default:
			it.Err = err.Error()
		}
		a.changed()
		return
	}
	it.Err = ""
	if !it.OwnTitle && m.Title != "" {
		it.Title = m.Title
	}
	if m.Channel != "" {
		it.Channel, it.ChannelURL = m.Channel, m.ChannelURL
	}
	if m.Avatar != "" {
		it.Avatar = m.Avatar
	}
	if m.Thumb != "" {
		it.Thumb = m.Thumb
	}
	if m.Count > 0 {
		it.Count = m.Count
	}
	sp.keepOutline(itemID, m.Outline)
	a.changed()
}

// refreshItems fetches the items again.
func (a *app) refreshItems(ids []string) {
	for _, id := range ids {
		a.fetch(a.lib.Active, id)
	}
}

// ── Items ───────────────────────────────────────────────────────────────

func (a *app) openItem(id string) {
	if it := a.sp().item(id); it != nil && a.c != nil {
		a.c.OpenURL(it.OpenURL())
	}
}

func (a *app) togglePin(ids []string) {
	if len(ids) == 0 {
		return
	}
	sp := a.sp()
	// Pins all unless all are pinned already.
	pin := slices.ContainsFunc(ids, func(id string) bool { it := sp.item(id); return it != nil && !it.Pinned })
	a.change(true, func(sp *Space) {
		for _, id := range ids {
			if it := sp.item(id); it != nil && it.Pinned != pin {
				it.Pinned = pin
				it.PinnedAt = time.Now()
			}
		}
	})
	if pin {
		a.toast("Épinglé")
	} else {
		a.toast("Désépinglé")
	}
}

// pinAll pins items, as dropping them onto Pinned does.
func (a *app) pinAll(ids []string) {
	a.change(true, func(sp *Space) {
		for _, id := range ids {
			if it := sp.item(id); it != nil && !it.Pinned {
				it.Pinned, it.PinnedAt = true, time.Now()
			}
		}
	})
	a.toast("Épinglé")
}

// toggleDone marks items as watched to the end, or not.
func (a *app) toggleDone(ids []string) {
	if len(ids) == 0 {
		return
	}
	sp := a.sp()
	done := slices.ContainsFunc(ids, func(id string) bool { it := sp.item(id); return it != nil && !it.Done })
	a.change(true, func(sp *Space) {
		for _, id := range ids {
			if it := sp.item(id); it != nil && it.Done != done {
				it.Done, it.DoneAt = done, time.Now()
			}
		}
	})
	if a.c == nil {
		return
	}
	if done {
		a.notify("check", "Terminée", "Annuler", a.undoLast)
	} else {
		a.notify("check", "Marquée comme non terminée", "", nil)
	}
}

func (a *app) deleteItems(ids []string) {
	if len(ids) == 0 {
		return
	}
	gone := map[string]bool{}
	for _, id := range ids {
		gone[id] = true
	}
	a.change(true, func(sp *Space) {
		sp.Items = slices.DeleteFunc(sp.Items, func(it *Item) bool { return gone[it.ID] })
	})
	a.chosen.Clear()
	msg := "Playlist supprimée"
	if len(ids) > 1 {
		msg = fmt.Sprintf("%d playlists supprimées", len(ids))
	}
	if a.c != nil {
		a.notify("trash", msg, "Annuler", a.undoLast)
	}
}

// moveItems puts items in a folder, "" for Unsorted.
func (a *app) moveItems(ids []string, folder string) {
	if len(ids) == 0 {
		return
	}
	a.change(true, func(sp *Space) {
		for _, id := range ids {
			if it := sp.item(id); it != nil {
				it.Folder = folder
			}
		}
	})
	name := "Non triées"
	if f := a.sp().folder(folder); f != nil {
		name = f.Name
	}
	if a.c != nil {
		a.notify("move", fmt.Sprintf("Déplacé vers %s", name), "Annuler", a.undoLast)
	}
}

// placeBefore moves items before another in the manual order, which it
// then shows.
func (a *app) placeBefore(ids []string, before string) {
	if slices.Contains(ids, before) {
		return
	}
	shown := ui.Untrack(a.shown)
	if a.sortBy.Peek() != "manual" {
		// The order shown becomes the manual order.
		a.change(false, func(sp *Space) {
			for i, it := range shown {
				sp.item(it.ID).Order = float64(i)
			}
		})
		a.sortBy.Set("manual")
		shown = ui.Untrack(a.shown)
	}
	var keys []string
	for _, it := range shown {
		keys = append(keys, it.ID)
	}
	moving := map[string]bool{}
	for _, id := range ids {
		moving[id] = true
	}
	var rest []string
	for _, k := range keys {
		if !moving[k] {
			rest = append(rest, k)
		}
	}
	at := slices.Index(rest, before)
	if at < 0 {
		at = len(rest)
	}
	order := append(append(append([]string{}, rest[:at]...), ids...), rest[at:]...)
	a.change(true, func(sp *Space) {
		for i, id := range order {
			if it := sp.item(id); it != nil {
				it.Order = float64(i)
			}
		}
	})
}

// ── Folders and spaces ──────────────────────────────────────────────────

// newFolder makes a folder in parent and asks for its name.
func (a *app) newFolder(parent string) { a.newFolderFor(parent, nil) }

// newFolderFor asks for the name of a folder to make in parent, into
// which ids then move: nothing is made until the name is given.
func (a *app) newFolderFor(parent string, ids []string) {
	a.pendingMove = ids
	a.renameText.Set("")
	a.renaming.Set("newfolder:" + parent)
}

// makeFolder makes the folder named in parent.
func (a *app) makeFolder(parent, name string) {
	f := &Folder{ID: newID(), Parent: parent, Name: name, Color: 6, Created: time.Now()}
	a.change(true, func(sp *Space) {
		f.Order = float64(len(sp.children(parent)))
		sp.Folders = append(sp.Folders, f)
	})
	if parent != "" {
		a.open.Add(parent)
	}
	if ids := a.pendingMove; len(ids) > 0 {
		a.pendingMove = nil
		a.moveItems(ids, f.ID)
	}
}

func (a *app) deleteFolder(id string) {
	f := a.sp().folder(id)
	if f == nil {
		return
	}
	a.change(true, func(sp *Space) { sp.deleteFolder(id) })
	a.fixNav()
	if a.c != nil {
		a.notify("trash", "Dossier « "+f.Name+" » supprimé", "Annuler", a.undoLast)
	}
}

// moveFolder puts a folder in another, "" for the top.
func (a *app) moveFolder(id, parent string) {
	sp := a.sp()
	if id == parent || sp.descendants(id)[parent] {
		return
	}
	a.change(true, func(sp *Space) {
		if f := sp.folder(id); f != nil {
			f.Parent = parent
			f.Order = float64(len(sp.children(parent)))
		}
	})
	if parent != "" {
		a.open.Add(parent)
	}
}

func (a *app) setFolderColor(id string, color int) {
	a.change(true, func(sp *Space) {
		if f := sp.folder(id); f != nil {
			f.Color = color
		}
	})
}

// newSpace asks for the name of a space, made once it is given.
func (a *app) newSpace() {
	a.renameText.Set("")
	a.renaming.Set("newspace:")
}

// makeSpace makes the space named, and goes to it.
func (a *app) makeSpace(name string) {
	sp := &Space{ID: newID(), Name: noEmoji(name), Color: len(a.lib.Spaces) % len(folderColors)}
	a.undo = append(a.undo, a.lib.clone())
	a.lib.Spaces = append(a.lib.Spaces, sp)
	a.switchSpace(sp.ID)
}

func (a *app) switchSpace(id string) {
	if a.lib.space(id) == nil {
		return
	}
	// Each space comes back on its own page.
	if a.navs == nil {
		a.navs = map[string]string{}
	}
	a.navs[a.lib.Active] = a.nav.Peek()
	a.lib.Active = id
	a.nav.Set(a.validNav(a.navs[id]))
	a.back, a.forward = nil, nil
	a.query.Set("")
	a.chosen.Clear()
	a.selected.Set("")
	a.changed()
}

func (a *app) deleteSpace(id string) {
	if len(a.lib.Spaces) < 2 {
		a.toast("Il faut garder au moins un space")
		return
	}
	a.undo = append(a.undo, a.lib.clone())
	name := a.lib.space(id).Name
	a.lib.Spaces = slices.DeleteFunc(a.lib.Spaces, func(s *Space) bool { return s.ID == id })
	if a.lib.Active == id {
		a.switchSpace(a.lib.Spaces[0].ID)
	} else {
		a.changed()
	}
	if a.c != nil {
		a.notify("trash", "Space « "+name+" » supprimé", "Annuler", a.undoLast)
	}
}

// ── Renaming ────────────────────────────────────────────────────────────

func (a *app) startRename(what string) {
	kind, id, _ := strings.Cut(what, ":")
	sp := a.sp()
	switch kind {
	case "item":
		if it := sp.item(id); it != nil {
			a.renameText.Set(it.DisplayTitle())
		}
	case "folder":
		if f := sp.folder(id); f != nil {
			a.renameText.Set(f.Name)
		}
	case "space":
		if s := a.lib.space(id); s != nil {
			// The emoji shows as the field's icon, not in its text.
			a.renameText.Set(s.Name)
		}
	}
	a.renaming.Set(what)
}

func (a *app) commitRename() {
	what := a.renaming.Peek()
	name := strings.TrimSpace(a.renameText.Peek())
	a.renaming.Set("")
	if name == "" {
		return
	}
	kind, id, _ := strings.Cut(what, ":")
	switch kind {
	case "newfolder":
		a.makeFolder(id, name)
	case "newspace":
		a.makeSpace(name)
	case "item":
		a.change(true, func(sp *Space) {
			if it := sp.item(id); it != nil {
				it.Title, it.OwnTitle = name, true
			}
		})
	case "folder":
		a.change(true, func(sp *Space) {
			if f := sp.folder(id); f != nil {
				f.Emoji, f.Name = "", noEmoji(name)
			}
		})
	case "space":
		if s := a.lib.space(id); s != nil {
			a.undo = append(a.undo, a.lib.clone())
			s.Emoji, s.Name = "", noEmoji(name)
			a.changed()
		}
	}
}

// noEmoji takes an emoji off the start of a name: names have none.
func noEmoji(name string) string {
	if _, rest := splitEmoji(name); rest != "" {
		return rest
	}
	return name
}

// splitEmoji splits "🎵 Musique" into its emoji and its name.
func splitEmoji(s string) (string, string) {
	first, rest, ok := strings.Cut(s, " ")
	if !ok || first == "" {
		return "", s
	}
	for _, r := range first {
		if r < 0x2000 {
			return "", s
		}
	}
	return first, strings.TrimSpace(rest)
}

// ── Tags ────────────────────────────────────────────────────────────────

// addTag gives items a tag.
func (a *app) addTag(ids []string, tag string) {
	a.change(true, func(sp *Space) {
		for _, id := range ids {
			if it := sp.item(id); it != nil {
				it.Tags = joinTags(append(it.TagList(), tag))
			}
		}
	})
}

// removeTag takes a tag from items.
func (a *app) removeTag(ids []string, tag string) {
	a.change(true, func(sp *Space) {
		for _, id := range ids {
			if it := sp.item(id); it != nil {
				it.Tags = joinTags(slices.DeleteFunc(it.TagList(), func(t string) bool { return strings.EqualFold(t, tag) }))
			}
		}
	})
}

func (a *app) startTagging(id string) {
	if it := a.sp().item(id); it != nil {
		a.tagText.Set(it.TagList())
		a.tagging.Set(id)
	}
}

func (a *app) commitTags() {
	id := a.tagging.Peek()
	a.tagging.Set("")
	a.change(true, func(sp *Space) {
		if it := sp.item(id); it != nil {
			it.Tags = joinTags(a.tagText.Peek())
		}
	})
}

// newTag makes a tag, with no playlist yet, and shows it.
func (a *app) newTag(name string) {
	name = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "#"))
	if name == "" {
		return
	}
	a.change(true, func(sp *Space) {
		for _, t := range sp.tags() {
			if strings.EqualFold(t.Name, name) {
				return
			}
		}
		sp.Tags = append(sp.Tags, name)
	})
	// Playlists chosen get it at once.
	if ids := a.chosen.PeekKeys(); len(ids) > 0 {
		a.addTag(ids, name)
	}
}

// startNewTag asks for the name of a new tag.
func (a *app) startNewTag() {
	a.renameText.Set("")
	a.renaming.Set("newtag:")
}

// deleteTag takes a tag from every playlist, and forgets it.
func (a *app) deleteTag(name string) {
	a.change(true, func(sp *Space) {
		sp.Tags = slices.DeleteFunc(sp.Tags, func(t string) bool { return strings.EqualFold(t, name) })
		for _, it := range sp.Items {
			it.Tags = joinTags(slices.DeleteFunc(it.TagList(), func(t string) bool { return strings.EqualFold(t, name) }))
		}
	})
	a.fixTagNav()
}

// renameTag renames a tag on every item of the space.
func (a *app) renameTag(from, to string) {
	a.change(true, func(sp *Space) { sp.renameTag(from, to) })
	if a.nav.Peek() == "t:"+from {
		a.nav.Set("t:" + to)
	}
}
