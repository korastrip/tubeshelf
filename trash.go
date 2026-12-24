package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// A video deleted from the Téléchargées page goes to the Trash, with its
// subtitles, and leaves ytpl's index; the toast's Annuler puts it back. So
// does a video finished, when the settings ask for it (playend.go).

// videoFiles are a video's file and the subtitles ytpl kept beside it
// ("name.fr.srt").
func videoFiles(path string) []string {
	files := []string{path}
	dir, base := filepath.Split(path)
	stem := strings.TrimSuffix(base, filepath.Ext(base)) + "."
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if n := e.Name(); n != base && strings.HasPrefix(n, stem) && strings.HasSuffix(n, ".srt") {
			files = append(files, filepath.Join(dir, n))
		}
	}
	return files
}

// diskSize is what a video takes on the disk, its subtitles included.
func diskSize(path string) int64 {
	var n int64
	for _, f := range videoFiles(path) {
		if st, err := os.Stat(f); err == nil {
			n += st.Size()
		}
	}
	return n
}

// sizeText is a size as the Finder gives it: in powers of 1000, with a
// decimal comma.
func sizeText(b int64) string {
	f := float64(b)
	var out string
	switch {
	case b < 1000:
		out = fmt.Sprintf("%d o", b)
	case b < 1e6:
		out = fmt.Sprintf("%.0f ko", f/1e3)
	case b < 1e7:
		out = fmt.Sprintf("%.1f Mo", f/1e6)
	case b < 1e9:
		out = fmt.Sprintf("%.0f Mo", f/1e6)
	case b < 1e11:
		out = fmt.Sprintf("%.2f Go", f/1e9)
	default:
		out = fmt.Sprintf("%.0f Go", f/1e9)
	}
	return strings.Replace(out, ".", ",", 1)
}

// trashedVideo is a video put in the Trash: its entry in the index, and
// where each of its files went.
type trashedVideo struct {
	ID    string
	Entry json.RawMessage
	Moved [][2]string // from, to
	Size  int64
}

// withIndex changes ytpl's index under its lock, as ytpl does, so that a
// download ending meanwhile is not lost. The index keeps the fields
// TubeShelf does not know.
func withIndex(change func(idx map[string]json.RawMessage) error) error {
	// The path is taken once: reading one index and writing another loses
	// the second.
	path := ytplIndexPath()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "index.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)

	idx := map[string]json.RawMessage{}
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &idx); err != nil {
			return fmt.Errorf("index de ytpl illisible : %w", err)
		}
	}
	if err := change(idx); err != nil {
		return err
	}
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// trashPath is a free name in the Trash for a file: its own, or "name 2"…
func trashPath(trash, name string) string {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	p := filepath.Join(trash, name)
	for i := 2; ; i++ {
		if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
			return p
		}
		p = filepath.Join(trash, fmt.Sprintf("%s %d%s", stem, i, ext))
	}
}

// trashVideos puts videos in the Trash and takes them out of the index. A
// video whose files do not all move stays as it was; the others go.
func trashVideos(ids []string) ([]trashedVideo, error) {
	return moveToTrash(ids, func(localVideo) error { return nil }, removeIfEmpty)
}

// moveToTrash is trashVideos for the videos that check lets go, under the
// index's lock; left runs with the folder of each that went.
func moveToTrash(ids []string, check func(localVideo) error, left func(dir string)) ([]trashedVideo, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	trash := filepath.Join(home, ".Trash")
	var done []trashedVideo
	var firstErr error
	err = withIndex(func(idx map[string]json.RawMessage) error {
		for _, id := range ids {
			raw, ok := idx[id]
			if !ok {
				continue
			}
			var v localVideo
			if json.Unmarshal(raw, &v) != nil || v.Path == "" {
				continue
			}
			if err := check(v); err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			tv := trashedVideo{ID: id, Entry: raw}
			var moveErr error
			for _, f := range videoFiles(v.Path) {
				st, err := os.Stat(f)
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				to := trashPath(trash, filepath.Base(f))
				if err == nil {
					err = os.Rename(f, to)
				}
				if err != nil {
					moveErr = err
					break
				}
				tv.Moved = append(tv.Moved, [2]string{f, to})
				tv.Size += st.Size()
			}
			if moveErr != nil {
				for _, m := range tv.Moved {
					_ = os.Rename(m[1], m[0])
				}
				if firstErr == nil {
					firstErr = moveErr
				}
				continue
			}
			delete(idx, id)
			done = append(done, tv)
			left(filepath.Dir(v.Path))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return done, firstErr
}

// removeIfEmpty removes a playlist's folder in Movies once its last video
// left it, the Finder's .DS_Store aside.
func removeIfEmpty(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.Name() != ".DS_Store" {
			return
		}
	}
	_ = os.Remove(filepath.Join(dir, ".DS_Store"))
	_ = os.Remove(dir)
}

// restoreVideos takes videos back out of the Trash, where they were.
func restoreVideos(videos []trashedVideo) error {
	var firstErr error
	err := withIndex(func(idx map[string]json.RawMessage) error {
		for _, tv := range videos {
			ok := true
			for _, m := range tv.Moved {
				_ = os.MkdirAll(filepath.Dir(m[0]), 0o755)
				if err := os.Rename(m[1], m[0]); err != nil {
					ok = false
					if firstErr == nil {
						firstErr = err
					}
				}
			}
			if ok {
				idx[tv.ID] = tv.Entry
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return firstErr
}
