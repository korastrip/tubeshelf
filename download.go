package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Videos are downloaded by ytpl, the command-line tool that fetches them
// with their subtitles into ~/Movies. TubeShelf starts it, and reads the
// index ytpl keeps of what it downloaded to know which videos are on the
// Mac: those play from the disk, the others download.

func ytplIndexPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "ytpl", "index.json")
}

// localVideo is a video ytpl downloaded, as its index has it.
type localVideo struct {
	ID            string    `json:"-"`
	Path          string    `json:"path"`
	Title         string    `json:"title"`
	Playlist      string    `json:"playlist"`
	PlaylistTitle string    `json:"playlistTitle"`
	Channel       string    `json:"channel"`
	Index         int       `json:"index"`
	At            time.Time `json:"at"`
	Size          int64     `json:"-"` // on the disk, subtitles included
}

// localVideos are the videos on the Mac, by YouTube ID: those of the index
// whose file is still there.
func localVideos() map[string]localVideo {
	var idx map[string]localVideo
	data, err := os.ReadFile(ytplIndexPath())
	if err != nil || json.Unmarshal(data, &idx) != nil {
		return map[string]localVideo{}
	}
	out := make(map[string]localVideo, len(idx))
	for id, v := range idx {
		if _, err := os.Stat(v.Path); err == nil {
			v.ID = id
			v.Size = diskSize(v.Path)
			out[id] = v
		}
	}
	return out
}

// dlProgress is a download under way, as ytpl writes it in its progress
// folder, whoever started it: the app, its MCP server or the terminal.
type dlProgress struct {
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	PlaylistTitle string    `json:"playlistTitle"`
	Stage         string    `json:"stage"`
	Percent       float64   `json:"percent"`
	Speed         float64   `json:"speed"`
	ETA           int       `json:"eta"`
	PID           int       `json:"pid"`
	Started       time.Time `json:"started"`
}

// activeDownloads are the downloads whose ytpl still runs, the oldest
// first. A file left by a ytpl that was killed is not one.
func activeDownloads() []dlProgress {
	dir := filepath.Join(filepath.Dir(ytplIndexPath()), "progress")
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	var out []dlProgress
	for _, f := range files {
		var p dlProgress
		data, err := os.ReadFile(f)
		if err != nil || json.Unmarshal(data, &p) != nil || p.ID == "" || !alive(p.PID) {
			continue
		}
		out = append(out, p)
	}
	slices.SortFunc(out, func(x, y dlProgress) int { return x.Started.Compare(y.Started) })
	return out
}

func alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// isYouTube tells whether an item's videos can be downloaded: not
// Coursera's.
func isYouTube(kind string) bool { return kind == KindPlaylist || kind == KindVideo }

// ytplCommand is ytpl for an item's videos. An app opened from the Finder
// has a bare PATH, so the usual places of ytpl, yt-dlp, ffmpeg and deno are
// added to it.
func ytplCommand(it Item, videoIDs []string) (*exec.Cmd, error) {
	if !isYouTube(it.Kind) {
		return nil, errors.New("seules les vidéos YouTube se téléchargent")
	}
	home, _ := os.UserHomeDir()
	dirs := []string{filepath.Join(home, ".local", "bin"), filepath.Join(home, "go", "bin"), "/opt/homebrew/bin", "/usr/local/bin"}
	path := strings.Join(dirs, string(os.PathListSeparator)) + string(os.PathListSeparator) + os.Getenv("PATH")

	bin := ""
	for _, d := range filepath.SplitList(path) {
		if d == "" {
			continue
		}
		if st, err := os.Stat(filepath.Join(d, "ytpl")); err == nil && !st.IsDir() {
			bin = filepath.Join(d, "ytpl")
			break
		}
	}
	if bin == "" {
		return nil, errors.New("ytpl n'est pas installé")
	}

	args := []string{"-ids", strings.Join(videoIDs, ","), "https://www.youtube.com/playlist?list=" + it.YTID}
	if it.Kind == KindVideo {
		args = []string{"https://www.youtube.com/watch?v=" + it.YTID}
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = home
	cmd.Env = append(os.Environ(), "PATH="+path)
	return cmd, nil
}

// ytplLog is where ytpl's output goes, to see why a download failed.
func ytplLog() (*os.File, string) {
	home, _ := os.UserHomeDir()
	p := filepath.Join(home, "Library", "Logs", dataName(isDev), "ytpl.log")
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, p
	}
	fmt.Fprintf(f, "\n=== %s\n", time.Now().Format(time.DateTime))
	return f, p
}

// startDownload starts ytpl in the background, apart from the caller, as
// the MCP server does: it goes on when the server stops.
func startDownload(it Item, videoIDs []string) (string, error) {
	cmd, err := ytplCommand(it, videoIDs)
	if err != nil {
		return "", err
	}
	log, logPath := ytplLog()
	if log != nil {
		fmt.Fprintln(log, strings.Join(cmd.Args, " "))
		cmd.Stdout, cmd.Stderr = log, log
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		if log != nil {
			log.Close()
		}
		return "", err
	}
	go func() {
		_ = cmd.Wait()
		if log != nil {
			log.Close()
		}
	}()
	return logPath, nil
}

// lastError is the line ytpl ended on when it failed.
func lastError(out []byte) string {
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if strings.HasPrefix(l, "✗") || strings.HasPrefix(l, "erreur") || strings.HasPrefix(l, "ERROR") {
			return strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(l, "✗"), "erreur :"))
		}
	}
	return ""
}

// refreshActive reads the downloads under way again; the window's clock
// calls it every second.
func (a *app) refreshActive() { a.active.Set(activeDownloads()) }

// refreshLocal reads ytpl's index again when it changed, or always.
func (a *app) refreshLocal(always bool) {
	m := modTime(ytplIndexPath())
	if !always && m.Equal(a.localMod) {
		return
	}
	a.localMod = m
	a.local.Set(localVideos())
}

// localPath follows the index, for bindings; peekLocal reads it once, for
// handlers.
func (a *app) localPath(videoID string) (string, bool) {
	v, ok := a.local.Get()[videoID]
	return v.Path, ok
}

func (a *app) peekLocal(videoID string) (string, bool) {
	v, ok := a.local.Peek()[videoID]
	return v.Path, ok
}

// busy tells whether a video is being downloaded, from here or elsewhere.
func (a *app) busy(videoID string) bool {
	return a.downloading.Has(videoID) || slices.ContainsFunc(a.active.Get(), func(p dlProgress) bool { return p.ID == videoID })
}

// openExternal opens a file in its app, or a link in the browser, as the
// Finder does. Tests replace it.
var openExternal = func(target string) {
	cmd := exec.Command("open", target)
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}

// downloadVideo downloads a video of a playlist; without ytpl, it opens on
// YouTube.
func (a *app) downloadVideo(itemID, videoID string) {
	it := a.sp().item(itemID)
	if it == nil || a.c == nil || a.downloading.PeekHas(videoID) {
		return
	}
	title := videoID
	if t := a.sp().Tracks[itemID]; t != nil {
		for _, v := range t.Videos {
			if v.ID == videoID {
				title = v.Title
			}
		}
	}
	cmd, err := ytplCommand(*it, []string{videoID})
	if err != nil {
		a.notify("alert", "Impossible de télécharger ("+err.Error()+") : ouverture sur YouTube", "", nil)
		a.openYouTube(itemID, videoID)
		return
	}
	err = a.runYtpl(cmd, videoID, title, func(path, why string) {
		if why != "" {
			a.notify("alert", "Téléchargement raté : "+why, "YouTube", func() { a.openYouTube(itemID, videoID) })
			return
		}
		a.notify("check", "Vidéo téléchargée", "Lire", func() { a.playLocal(itemID, videoID, path) })
	})
	if err != nil {
		a.notify("alert", "Impossible de télécharger : "+err.Error(), "", nil)
	}
}

// runYtpl runs ytpl for a video, and done on the main thread as it ends,
// with where the video is, or why it is not there.
func (a *app) runYtpl(cmd *exec.Cmd, videoID, title string, done func(path, why string)) error {
	// ytpl writes to a file of its own, never to a pipe to the app, and runs
	// in its own session: quitting the app does not stop the download.
	outFile, err := os.CreateTemp("", "tubeshelf-ytpl-*.log")
	if err != nil {
		return err
	}
	cmd.Stdout, cmd.Stderr = outFile, outFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		outFile.Close()
		os.Remove(outFile.Name())
		return err
	}
	a.pendingTitles[videoID] = title
	a.downloading.Add(videoID)
	go func() {
		err := cmd.Wait()
		outFile.Close()
		out, _ := os.ReadFile(outFile.Name())
		os.Remove(outFile.Name())
		if log, _ := ytplLog(); log != nil {
			fmt.Fprintln(log, strings.Join(cmd.Args, " "))
			log.Write(out)
			log.Close()
		}
		a.post(func() {
			a.downloading.Delete(videoID)
			delete(a.pendingTitles, videoID)
			a.refreshLocal(true)
			a.refreshActive()
			path, ok := a.peekLocal(videoID)
			if err == nil && ok {
				done(path, "")
				return
			}
			why := lastError(out)
			if why == "" {
				why = "voir ~/Library/Logs/" + dataName(isDev) + "/ytpl.log"
			}
			done("", why)
		})
	}()
	return nil
}

// downloadButton plays a video from the Mac, or downloads it, and spins
// while it does.
func (a *app) downloadButton(itemID string, v Video) {
	busy := func() bool { return a.busy(v.ID) }
	local := func() bool { _, ok := a.localPath(v.ID); return ok }
	label := func() string {
		switch {
		case busy():
			return "Téléchargement…"
		case local():
			return "Lire depuis le Mac"
		}
		return "Télécharger"
	}
	ui.Button("").Label(label).Tooltip(label).Style(miniBtn, muted, s.NoShrink(true)).
		Disabled(busy).OnClick(func() {
		if p, ok := a.peekLocal(v.ID); ok {
			a.playLocal(itemID, v.ID, p)
			return
		}
		a.downloadVideo(itemID, v.ID)
	}).Children(func() {
		ui.Show(busy, func() { ui.Spinner().Style(iconSm) }, func() {
			ui.Show(local, func() { ui.Icon(icon("play")).Style(iconSm) }, func() { ui.Icon(icon("download")).Style(iconSm) })
		})
	})
}

// downloadVideos is the MCP server's download_video: it starts ytpl for the
// videos asked that are not on the Mac yet.
func (srv *mcpServer) downloadVideos(lib *Library, a toolArgs) (string, error) {
	sp, it, err := findItem(lib, a.Space, a.ID)
	if err != nil {
		return "", err
	}
	if !isYouTube(it.Kind) {
		return "", errors.New("seules les playlists et vidéos YouTube se téléchargent, pas Coursera")
	}

	var ids []string
	titles := map[string]string{}
	if it.Kind == KindVideo {
		ids = []string{it.YTID}
		titles[it.YTID] = it.DisplayTitle()
	} else {
		if sp, it, err = srv.trackedItem(lib, a.Space, a.ID, false); err != nil {
			return "", err
		}
		entries := sp.entryList(it)
		seen := map[string]bool{}
		add := func(e entry) {
			if !seen[e.Key] {
				seen[e.Key] = true
				ids = append(ids, e.Key)
				titles[e.Key] = e.Title
			}
		}
		for _, raw := range a.Entries {
			k, err := entryKey(entries, raw)
			if err != nil {
				return "", err
			}
			for _, e := range entries {
				if e.Key == k {
					add(e)
				}
			}
		}
		picked := 0
		for _, e := range entries {
			if picked >= a.Next {
				break
			}
			if !sp.checked(it.ID, e.Key) && !seen[e.Key] {
				add(e)
				picked++
			}
		}
		if len(ids) == 0 {
			if a.Next > 0 {
				return "", errors.New("tout est déjà coché dans cette playlist")
			}
			return "", errors.New("il faut entries ou next")
		}
	}

	local := localVideos()
	active := activeDownloads()
	var todo []string
	var b strings.Builder
	for _, id := range ids {
		if v, ok := local[id]; ok {
			fmt.Fprintf(&b, "Déjà sur le Mac : %s · %s\n", titles[id], v.Path)
			continue
		}
		if i := slices.IndexFunc(active, func(p dlProgress) bool { return p.ID == id }); i >= 0 {
			fmt.Fprintf(&b, "Déjà en cours : %s · %s\n", titles[id], progressText(active[i]))
			continue
		}
		todo = append(todo, id)
	}
	if len(todo) == 0 {
		return b.String(), nil
	}
	logPath, err := startDownload(*it, todo)
	if err != nil {
		return "", err
	}
	fmt.Fprintf(&b, "Téléchargement lancé en arrière-plan : %d vidéo(s) de %s, dans ~/Movies.\n", len(todo), it.DisplayTitle())
	for _, id := range todo {
		fmt.Fprintf(&b, "- %s\n", titles[id])
	}
	fmt.Fprintf(&b, "Journal : %s\n", logPath)
	return b.String(), nil
}
