package main

import "testing"

func TestMarkWatched(t *testing.T) {
	a, saves := newTestApp(t)
	withHistory(a)
	// i1-v10 is not checked; i1-v0 is.
	a.markWatched("i1-v10")
	if !a.sp().checked("i1", "i1-v10") || *saves != 1 {
		t.Fatalf("not checked, %d saves", *saves)
	}
	// A video checked stays checked, without a save.
	a.markWatched("i1-v0")
	a.markWatched("unknown")
	if !a.sp().checked("i1", "i1-v0") || *saves != 1 {
		t.Fatalf("checked video changed, %d saves", *saves)
	}
}

func TestKeepPosition(t *testing.T) {
	a, _ := newTestApp(t)
	a.keepPosition("v", 123.456, 600)
	if p := a.positions()["v"]; p != 123.5 {
		t.Fatalf("position %v", p)
	}
	// Near the end, the video starts over next time.
	a.keepPosition("v", 590, 600)
	if _, ok := a.positions()["v"]; ok {
		t.Fatal("position kept at the end")
	}
	a.keepPosition("w", 2, 600)
	if _, ok := a.positions()["w"]; ok {
		t.Fatal("position kept at the start")
	}
}
