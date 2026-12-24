package main

import "testing"

func TestFirstClickCount(t *testing.T) {
	type press struct {
		clicks  int
		inFront bool
		at      float64
		want    int
	}
	for name, presses := range map[string][]press{
		"brings to the front, then again":   {{1, true, 9.9, 0}, {1, true, 12, 1}, {2, true, 12.2, 2}},
		"before the window tells it is":     {{1, false, 11, 0}, {1, true, 13, 1}},
		"does not count for a double click": {{1, true, 9.9, 0}, {2, true, 10.1, 1}, {3, true, 10.3, 2}, {1, true, 14, 1}, {2, true, 14.2, 2}},
		"in front already":                  {{1, true, 11, 1}, {2, true, 11.2, 2}},
		"twice while not in front":          {{1, false, 11, 0}, {2, false, 11.2, 0}, {1, true, 13, 1}, {2, true, 13.2, 2}},
	} {
		var f firstClick
		f.front(10)
		for i, p := range presses {
			if n := f.count(p.clicks, p.inFront, p.at); n != p.want {
				t.Errorf("%s: press %d counts %d, want %d", name, i+1, n, p.want)
			}
		}
	}
}

func TestComingBackKeepsPlayback(t *testing.T) {
	for _, own := range []bool{false, true} {
		for _, playing := range []bool{true, false} {
			th := newTheater(t)
			th.a.changeSettings(func(st *settings) { st.PlayerWindow = own })
			p := th.play("v1")
			if p.own != own {
				t.Fatal("not in the window asked for")
			}
			th.tick(5)
			if !playing {
				p.toggle()
			}
			same := func(what string) {
				t.Helper()
				th.tick(0)
				if th.e.st.Playing != playing || p.playing.Peek() != playing {
					t.Errorf("own window %v, playing %v: %s changes it", own, playing, what)
				}
			}
			th.a.firstClick.front(100)
			same("the front")
			th.a.pressVideo(p, 1, true, 99.9)
			same("the click to the front")
			th.a.playLocal("i1", "v1", th.path("v1"))
			same("opening it again")
			th.a.pressVideo(p, 1, true, 103)
			if th.e.st.Playing == playing {
				t.Errorf("own window %v, playing %v: the next click does nothing", own, playing)
			}
		}
	}
}
