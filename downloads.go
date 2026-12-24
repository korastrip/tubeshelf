package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// The Téléchargées page: the downloads under way, with how far along they
// are, and the videos on the Mac, which open in the player. Its row in
// the sidebar shows only when there is one or the other.

const navDownloads = "downloads"

// dlCard holds rows of the page: the downloads under way, a playlist's
// videos.
var dlCard = s.Of(s.Width(s.Fill), s.Radius(innerRadius-6), s.Background(chipBg), s.Padding(4), s.Gap(2))

// inProgress is what downloads now: what ytpl tells of it, and the
// downloads just started here that it has not told of yet.
func (a *app) inProgress() []dlProgress {
	out := slices.Clone(a.active.Get())
	for _, id := range a.downloading.Keys() {
		if !slices.ContainsFunc(out, func(p dlProgress) bool { return p.ID == id }) {
			out = append(out, dlProgress{ID: id, Title: a.pendingTitles[id], Stage: "démarrage"})
		}
	}
	return out
}

// dlGroup is the videos on the Mac of one playlist, in its order; ID is
// the playlist's, or loneVideos for the videos downloaded alone.
type dlGroup struct {
	ID, Title, Channel, Avatar string
	Last                       time.Time
	Videos                     []localVideo
	Size                       int64 // its videos' on the disk
}

const loneVideos = "~"

// downloadGroups are the videos on the Mac by playlist, the playlist
// downloaded from last first. Its title and channel are TubeShelf's when it
// has the playlist, else what ytpl wrote.
func (a *app) downloadGroups() []dlGroup {
	a.rev.Get()
	byID := map[string]*dlGroup{}
	var groups []*dlGroup
	for _, v := range a.local.Get() {
		key := v.Playlist
		if key == "" {
			key = loneVideos
		}
		g := byID[key]
		if g == nil {
			g = &dlGroup{ID: key}
			byID[key] = g
			groups = append(groups, g)
		}
		g.Videos = append(g.Videos, v)
		g.Size += v.Size
		if v.At.After(g.Last) {
			g.Last = v.At
		}
	}
	out := make([]dlGroup, 0, len(groups))
	for _, g := range groups {
		a.describeGroup(g)
		slices.SortFunc(g.Videos, func(x, y localVideo) int {
			if c := a.videoPos(x) - a.videoPos(y); c != 0 {
				return c
			}
			return strings.Compare(x.Title, y.Title)
		})
		out = append(out, *g)
	}
	slices.SortFunc(out, func(x, y dlGroup) int {
		if (x.ID == loneVideos) != (y.ID == loneVideos) {
			if x.ID == loneVideos {
				return 1
			}
			return -1
		}
		if c := y.Last.Compare(x.Last); c != 0 {
			return c
		}
		return strings.Compare(x.ID, y.ID)
	})
	return out
}

func sameGroups(x, y []dlGroup) bool {
	return slices.EqualFunc(x, y, func(p, q dlGroup) bool {
		return p.ID == q.ID && p.Title == q.Title && p.Channel == q.Channel && p.Avatar == q.Avatar &&
			slices.EqualFunc(p.Videos, q.Videos, func(v, w localVideo) bool { return v == w })
	})
}

func (a *app) describeGroup(g *dlGroup) {
	if g.ID == loneVideos {
		g.Title = "Vidéos seules"
		return
	}
	for _, sp := range a.lib.Spaces {
		for _, it := range sp.Items {
			if it.Kind == KindPlaylist && it.YTID == g.ID {
				g.Title, g.Channel, g.Avatar = it.DisplayTitle(), it.Channel, it.Avatar
				return
			}
		}
	}
	for _, v := range g.Videos {
		if g.Title == "" {
			g.Title = v.PlaylistTitle
		}
		if g.Channel == "" {
			g.Channel = v.Channel
		}
	}
	if g.Title == "" {
		g.Title = lastDir(g.Videos[0].Path)
	}
}

// videoPos is a video's number in its playlist: its place in the videos
// TubeShelf knows of it, else what ytpl wrote, else the number its file
// starts with. Unknown, it goes last.
func (a *app) videoPos(v localVideo) int {
	if v.Playlist != "" {
		for _, sp := range a.lib.Spaces {
			for _, it := range sp.Items {
				if it.YTID != v.Playlist {
					continue
				}
				if t := sp.Tracks[it.ID]; t != nil {
					if i := slices.IndexFunc(t.Videos, func(x Video) bool { return x.ID == v.ID }); i >= 0 {
						return i + 1
					}
				}
			}
		}
	}
	if v.Index > 0 {
		return v.Index
	}
	if m := reFileNumber.FindStringSubmatch(filepath.Base(v.Path)); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			return n
		}
	}
	return 1 << 30
}

var reFileNumber = regexp.MustCompile(`^(\d+) - `)

func (a *app) hasDownloads() bool { return len(a.local.Get()) > 0 || len(a.inProgress()) > 0 }

// downloadsRow is the sidebar's row of the page: a spinner while something
// downloads, else how many videos are on the Mac.
func (a *app) downloadsRow() {
	ui.Row().Style(navRowStyle,
		s.When(func() bool { return a.nav.Get() == navDownloads && a.query.Get() == "" }, navChosen),
	).Label("Téléchargées").OnClick(func() { a.goTo(navDownloads) }).Children(func() {
		ui.Icon(icon("download")).Style(iconMd, soft)
		ui.Text("Téléchargées").Style(oneLine, s.Grow(1))
		ui.Show(func() bool { return len(a.inProgress()) > 0 }, func() {
			ui.Spinner().Style(iconSm).Tooltip("Téléchargement en cours")
		}, func() {
			ui.Text(func() string { return itoa(len(a.local.Get())) }).Style(muted, small)
		})
		ui.Box().Style(s.Width(sideArrow), s.NoShrink(true))
	})
}

func (a *app) downloadsView() {
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(8, pageInset, 24, pageInset)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(24)).Children(func() {
			ui.Show(func() bool { return len(a.inProgress()) > 0 }, func() {
				a.downloadsSection("En cours", nil, func() {
					ui.Column().Style(dlCard).Children(func() {
						ui.For(a.inProgress, func(p dlProgress) string { return p.ID }, func(p dlProgress) {
							a.progressRow(p.ID)
						})
					})
				})
			})
			ui.Show(func() bool { return len(a.local.Get()) > 0 }, func() {
				groups := ui.NewMemoFunc(a.downloadGroups, sameGroups)
				a.downloadsSection("Sur le Mac", func() string {
					if n := localSize(a.local.Get()); n > 0 {
						return sizeText(n)
					}
					return ""
				}, func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						ui.For(groups.Get, func(g dlGroup) string { return g.ID }, func(g dlGroup) {
							a.groupView(g.ID, groups)
						})
					})
				})
			})
			ui.Show(func() bool { return !a.hasDownloads() }, func() {
				ui.Text("Aucune vidéo téléchargée.\nLe bouton ⤓ à côté d'une vidéo, dans l'aperçu d'une playlist, la télécharge.").
					Style(muted, s.LineHeight(1.5))
			})
		})
	})
}

// downloadsSection is a part of the page under its title; aside, when
// given, shows at the title's right.
func (a *app) downloadsSection(title string, aside func() string, rows func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Baseline), s.Gap(8), s.Padding(0, 0, 4, 0)).Children(func() {
			ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.Grow(1))
			if aside != nil {
				ui.Text(aside).Style(muted, s.FontSize(12.5), s.FontFeatures("tnum"), s.NoShrink(true))
			}
		})
		rows()
	})
}

// withSize adds a size to a count, when it is known.
func withSize(text string, size int64) string {
	if size <= 0 {
		return text
	}
	return text + " · " + sizeText(size)
}

// localSize is what the videos on the Mac take on its disk.
func localSize(m map[string]localVideo) int64 {
	var n int64
	for _, v := range m {
		n += v.Size
	}
	return n
}

// downloadThumb is a video's YouTube thumbnail, at the left of its row.
func downloadThumb(id string) {
	ui.Box().Style(s.Width(96), s.Height(54), s.Radius(8), s.Background(thumbBg), s.Overflow(s.Clip), s.NoShrink(true)).Children(func() {
		netimage.Image("https://i.ytimg.com/vi/"+id+"/mqdefault.jpg", netimage.Options{MaxSide: 320}).Style(fill)
	})
}

// progressRow is a download under way: its stage, its bar, its speed and
// what remains. It reads the download by its ID, as it changes every second.
func (a *app) progressRow(id string) {
	cur := func() dlProgress {
		for _, p := range a.inProgress() {
			if p.ID == id {
				return p
			}
		}
		return dlProgress{ID: id}
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Padding(8, 10), s.Radius(innerRadius-10), s.Align(s.Center)).
		Label(func() string { return cur().Title }).Children(func() {
		downloadThumb(id)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
			ui.Text(func() string { return orDash(cur().Title) }).Style(s.FontSize(bodySize), s.FontWeight(s.Semibold), oneLine)
			ui.Text(func() string { return progressText(cur()) }).Style(muted, s.FontSize(12), oneLine, s.FontFeatures("tnum"))
			ui.Box().Style(s.Width(s.Fill), s.Height(4), s.Radius(2), s.Background(thumbBg), s.Overflow(s.Clip)).Children(func() {
				ui.Box().Style(s.Height(s.Fill), s.Background(accent),
					s.Width(func() s.Length { return s.Percent(float32(cur().Percent)) }),
					ui.Animate(&ui.Transition{Animation: ui.Snappy}))
			})
		})
		ui.Text(func() string {
			if p := cur(); p.Stage == "vidéo" || p.Stage == "audio" {
				return fmt.Sprintf("%.0f %%", p.Percent)
			}
			return ""
		}).Style(muted, s.FontSize(12.5), s.FontFeatures("tnum"), s.NoShrink(true), s.Width(40), s.TextAlign(s.End))
	})
}

// progressText says where a download is: the playlist, then the stage.
func progressText(p dlProgress) string {
	var stage string
	switch p.Stage {
	case "vidéo", "audio":
		stage = "Téléchargement de la " + p.Stage
		if p.Stage == "audio" {
			stage = "Téléchargement de l'audio"
		}
		if p.Speed > 0 {
			stage += " · " + speedText(p.Speed)
		}
		if p.ETA > 0 {
			stage += fmt.Sprintf(" · reste %d:%02d", p.ETA/60, p.ETA%60)
		}
	case "sous-titres":
		stage = "Sous-titres…"
	case "intégration":
		stage = "Intégration des sous-titres…"
	case "incrustation":
		stage = "Incrustation des sous-titres…"
	default:
		stage = "Préparation…"
	}
	if p.PlaylistTitle != "" {
		return p.PlaylistTitle + " · " + stage
	}
	return stage
}

func speedText(b float64) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.1f Mo/s", b/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.0f ko/s", b/(1<<10))
	}
	return fmt.Sprintf("%.0f o/s", b)
}

// groupView is a playlist's videos on the Mac under its title and its
// channel; a click on them folds them, and they stay folded.
func (a *app) groupView(id string, groups *ui.Memo[[]dlGroup]) {
	cur := func() dlGroup {
		for _, g := range groups.Get() {
			if g.ID == id {
				return g
			}
		}
		return dlGroup{ID: id}
	}
	open := func() bool { return !a.dlClosed.Has(id) }
	toggle := func() {
		if a.dlClosed.PeekHas(id) {
			a.dlClosed.Delete(id)
		} else {
			a.dlClosed.Add(id)
		}
	}
	ui.Column().Style(dlCard).Children(func() {
		ui.Row().Style(s.Gap(10), s.Padding(8, 10), s.Radius(innerRadius-10), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(hoverBg))).
			Role(ui.RoleButton).Label(func() string { return cur().Title }).Expanded(open).OnClick(toggle).
			ContextMenu(func(m *ui.Menu) {
				g := cur()
				m.Item(trashGroupLabel(len(g.Videos))).Danger().OnClick(func() { a.trashLocal(videoIDs(g.Videos)) })
			}).Children(func() {
			ui.Show(open, func() { ui.Icon(icon("chevdown")).Style(iconSm, muted) }, func() { ui.Icon(icon("chev")).Style(iconSm, muted) })
			ui.Show(func() bool { return cur().Avatar != "" }, func() {
				ui.Box().Style(s.Width(26), s.Height(26), s.Radius(13), s.Overflow(s.Clip), s.Background(thumbBg), s.NoShrink(true)).Children(func() {
					ui.DynamicOn(func() string { return cur().Avatar }, func(src string) {
						netimage.Image(src, netimage.Options{MaxSide: 64}).Style(fill)
					})
				})
			}, func() {
				ui.Icon(icon("playlist")).Style(iconMd, soft)
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
				ui.Text(func() string { return cur().Title }).Style(s.FontSize(14), s.FontWeight(s.Semibold), oneLine)
				ui.Text(func() string { return cur().Channel }).Style(muted, s.FontSize(12), oneLine).
					Hidden(func() bool { return cur().Channel == "" })
			})
			ui.Text(func() string { g := cur(); return withSize(plural(len(g.Videos), "vidéo", "vidéos"), g.Size) }).
				Style(muted, s.FontSize(12), s.FontFeatures("tnum"), s.NoShrink(true))
			ui.Button("").Label(func() string { return trashGroupLabel(len(cur().Videos)) }).Tooltip(func() string { return trashGroupLabel(len(cur().Videos)) }).
				Style(miniBtn, muted, s.NoShrink(true)).
				OnClick(func() { a.trashLocal(videoIDs(cur().Videos)) }).Children(func() {
				ui.Icon(icon("trash")).Style(iconSm)
			})
		})
		ui.Show(open, func() {
			ui.For(func() []localVideo { return cur().Videos }, func(v localVideo) string { return v.ID }, a.localRow)
		})
	})
}

// localRow is a video on the Mac: a click plays it.
func (a *app) localRow(v localVideo) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Padding(8, 10), s.Radius(innerRadius-10), s.Align(s.Center),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(hoverBg))).
		Label(v.Title).Tooltip("Ouvrir dans le lecteur").OnClick(func() { a.playLocal("", v.ID, v.Path) }).
		ContextMenu(func(m *ui.Menu) {
			m.Item("Ouvrir dans le lecteur").OnClick(func() { a.playLocal("", v.ID, v.Path) })
			m.Item("Afficher dans le Finder").OnClick(func() { revealLocal(v.Path) })
			m.Separator()
			m.Item("Placer dans la Corbeille").Danger().OnClick(func() { a.trashLocal([]string{v.ID}) })
		}).Children(func() {
		downloadThumb(v.ID)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Text(orDash(v.Title)).Style(s.FontSize(bodySize), s.FontWeight(s.Semibold), oneLine)
			ui.Text(func() string { return a.localMeta(v) }).Style(muted, s.FontSize(12), oneLine)
		})
		ui.Button("").Label("Afficher dans le Finder").Tooltip("Afficher dans le Finder").Style(miniBtn, muted, s.NoShrink(true)).
			OnClick(func() { revealLocal(v.Path) }).Children(func() {
			ui.Icon(icon("folder")).Style(iconSm)
		})
		ui.Button("").Label("Lire").Tooltip("Ouvrir dans le lecteur").Style(miniBtn, muted, s.NoShrink(true)).
			OnClick(func() { a.playLocal("", v.ID, v.Path) }).Children(func() {
			ui.Icon(icon("play")).Style(iconSm)
		})
		ui.Button("").Label("Placer dans la Corbeille").Tooltip("Placer dans la Corbeille").Style(miniBtn, muted, s.NoShrink(true)).
			OnClick(func() { a.trashLocal([]string{v.ID}) }).Children(func() {
			ui.Icon(icon("trash")).Style(iconSm)
		})
	})
}

func trashGroupLabel(n int) string {
	if n == 1 {
		return "Placer la vidéo dans la Corbeille"
	}
	return "Placer les " + itoa(n) + " vidéos dans la Corbeille"
}

func videoIDs(vs []localVideo) []string {
	ids := make([]string, len(vs))
	for i, v := range vs {
		ids[i] = v.ID
	}
	return ids
}

// trashLocal puts videos of the Mac in the Trash, away from the main
// thread; the toast tells what it frees and puts them back.
func (a *app) trashLocal(ids []string) {
	if len(ids) == 0 {
		return
	}
	for _, id := range ids {
		a.aheadTried[id] = true // downloading ahead does not bring it back
	}
	a.trash(len(ids), func() ([]trashedVideo, error) { return trashVideos(ids) })
}

// trash runs move, which puts n videos in the Trash, away from the main
// thread, and tells what came of it.
func (a *app) trash(n int, move func() ([]trashedVideo, error)) {
	done := func(videos []trashedVideo, err error) {
		a.refreshLocal(true)
		if len(videos) == 0 {
			if err != nil {
				a.warn("Impossible de supprimer : " + err.Error())
			}
			return
		}
		var size int64
		for _, v := range videos {
			size += v.Size
		}
		msg := "Vidéo placée dans la Corbeille"
		if len(videos) > 1 {
			msg = itoa(len(videos)) + " vidéos placées dans la Corbeille"
		}
		msg += " · " + sizeText(size)
		if err != nil {
			msg += " (" + itoa(n-len(videos)) + " restée(s) : " + err.Error() + ")"
		}
		a.notify("trash", msg, "Annuler", func() { a.restoreLocal(videos) })
	}
	if a.c == nil && a.playerWin == nil { // a test without a view
		done(move())
		return
	}
	go func() {
		videos, err := move()
		a.post(func() { done(videos, err) })
	}()
}

func (a *app) restoreLocal(videos []trashedVideo) {
	c := a.c
	if c == nil {
		return
	}
	go func() {
		err := restoreVideos(videos)
		c.Post(func() {
			a.refreshLocal(true)
			if err != nil {
				a.notify("alert", "Impossible de remettre en place : "+err.Error(), "", nil)
			}
		})
	}()
}

// localMeta is the video's number in the playlist and when it came.
func (a *app) localMeta(v localVideo) string {
	a.rev.Get()
	parts := []string{}
	if n := a.videoPos(v); n < 1<<30 {
		parts = append(parts, "Vidéo "+itoa(n))
	}
	if v.Size > 0 {
		parts = append(parts, sizeText(v.Size))
	}
	if !v.At.IsZero() {
		parts = append(parts, "téléchargée le "+v.At.Local().Format("02/01/2006"))
	}
	return strings.Join(parts, " · ")
}

func lastDir(path string) string {
	i := strings.LastIndex(path, "/")
	if i <= 0 {
		return ""
	}
	dir := path[:i]
	return dir[strings.LastIndex(dir, "/")+1:]
}

// revealLocal shows the file in the Finder.
func revealLocal(path string) {
	cmd := exec.Command("open", "-R", path)
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}
