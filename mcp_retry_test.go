package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestMCPAddAgain fetches again a playlist whose title never came, and
// keeps its tags.
func TestMCPAddAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.json")
	lib := defaultLibrary()
	lib.Spaces[0].Items = []*Item{{ID: "i1", Kind: KindPlaylist, YTID: "PLoneoneoneoneone", Tags: "Swift", Err: "net/http: TLS handshake timeout"}}
	if err := lib.save(path); err != nil {
		t.Fatal(err)
	}
	got := mcpCall(t, path, testYouTube(t),
		`{"name":"add_playlists","arguments":{"urls":["https://www.youtube.com/playlist?list=PLoneoneoneoneone"],"tags":["Débutant"]}}`)
	it := loadLibrary(path).Spaces[0].Items[0]
	if !strings.Contains(got[0], "récupérée : Lo-fi beats") || it.Err != "" || it.Title != "Lo-fi beats" || it.Tags != "Swift,Débutant" {
		t.Errorf("%s\n%+v", got[0], it)
	}
}

// TestMCPRefresh fetches again what YouTube says of a playlist, keeping a
// title the user gave it.
func TestMCPRefresh(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.json")
	lib := defaultLibrary()
	lib.Spaces[0].Items = []*Item{
		{ID: "i1", Kind: KindPlaylist, YTID: "PLoneoneoneoneone", Err: "net/http: TLS handshake timeout"},
		{ID: "i2", Kind: KindPlaylist, YTID: "PLoneoneoneoneone", Title: "Mes beats", OwnTitle: true},
	}
	if err := lib.save(path); err != nil {
		t.Fatal(err)
	}
	got := mcpCall(t, path, testYouTube(t), `{"name":"refresh_playlists","arguments":{"ids":["i1","i2"]}}`)
	items := loadLibrary(path).Spaces[0].Items
	if !strings.Contains(got[0], "à jour : Lo-fi beats — Chill Channel") || items[0].Err != "" || items[0].Title != "Lo-fi beats" ||
		items[1].Title != "Mes beats" || items[1].Channel != "Chill Channel" {
		t.Errorf("%s\n%+v\n%+v", got[0], items[0], items[1])
	}
}

func TestMCPRenameSpace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.json")
	lib := defaultLibrary()
	lib.Spaces[0].Name = "Démo"
	if err := lib.save(path); err != nil {
		t.Fatal(err)
	}
	got := mcpCall(t, path, testYouTube(t), `{"name":"rename_space","arguments":{"space":"démo","name":"coco"}}`)
	if n := loadLibrary(path).Spaces[0].Name; n != "coco" || !strings.Contains(got[0], "renommé en « coco »") {
		t.Errorf("%s · %q", got[0], n)
	}
}
