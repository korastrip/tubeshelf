package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// applyMeta gives an item what YouTube or Coursera says of it now: its
// title (unless the user renamed it), channel, pictures and count. A
// course's outline comes with it, keeping what was checked.
func applyMeta(sp *Space, it *Item, m Meta) {
	if !it.OwnTitle && m.Title != "" {
		it.Title = m.Title
	}
	it.Channel, it.ChannelURL, it.Avatar, it.Thumb, it.Count, it.Err = m.Channel, m.ChannelURL, m.Avatar, m.Thumb, m.Count, ""
	sp.keepOutline(it.ID, m.Outline)
}

// refreshPlaylists is the MCP server's refresh_playlists: it fetches again
// what YouTube or Coursera says of items, and with videos their videos.
func (srv *mcpServer) refreshPlaylists(lib *Library, a toolArgs) (string, error) {
	if len(a.IDs) == 0 {
		return "", errors.New("il faut au moins un ID (voir list_playlists)")
	}
	sp, err := findSpace(lib, a.Space)
	if err != nil {
		return "", err
	}
	var items []Item
	for _, id := range a.IDs {
		it := sp.item(id)
		if it == nil {
			return "", fmt.Errorf("pas de playlist %q (voir list_playlists)", id)
		}
		items = append(items, *it)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	metas := make([]Meta, len(items))
	errs := make([]error, len(items))
	done := make(chan struct{})
	for i, it := range items {
		go func() {
			metas[i], errs[i] = fetchRef(ctx, srv.yt, srv.cr, Ref{it.Kind, it.YTID})
			done <- struct{}{}
		}()
	}
	for range items {
		<-done
	}

	// Read again: the app may have written while YouTube answered.
	lib2 := loadLibrary(srv.path)
	sp, err = findSpace(lib2, sp.ID)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for i, old := range items {
		it := sp.item(old.ID)
		if it == nil {
			continue
		}
		if errs[i] != nil {
			msg := errs[i].Error()
			if errors.Is(errs[i], ErrUnavailable) {
				msg = "privée ou introuvable"
			}
			fmt.Fprintf(&b, "- échec : %s [%s] (%s)\n", it.DisplayTitle(), it.ID, msg)
			continue
		}
		applyMeta(sp, it, metas[i])
		fmt.Fprintf(&b, "- à jour : %s — %s · %d vidéos [%s]\n", it.DisplayTitle(), orDash(it.Channel), it.Count, it.ID)
	}
	if err := lib2.save(srv.path); err != nil {
		return "", err
	}

	if a.Videos {
		for _, old := range items {
			if old.Kind != KindPlaylist && !isCoursera(old.Kind) {
				continue
			}
			it := old
			if err := srv.fetchTrack(&it); err != nil {
				fmt.Fprintf(&b, "- vidéos non rechargées : %s (%v)\n", it.DisplayTitle(), err)
				continue
			}
			fmt.Fprintf(&b, "- vidéos rechargées : %s\n", it.DisplayTitle())
		}
	}
	*lib = *loadLibrary(srv.path)
	return b.String(), nil
}
