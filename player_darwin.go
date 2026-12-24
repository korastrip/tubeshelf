//go:build darwin && !ios

package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo"
)

// The player is a window of its own with AVKit's AVPlayerView, as
// QuickTime Player's: play and pause, the timeline, the volume, the speed,
// full screen and Picture in Picture. It is made through the Objective-C
// runtime with purego, as MyGo's plugins do. A goroutine reads where the
// video is a few times a second, on the main thread; closing the window
// stops it and frees the player.

const (
	avKitPath        = "/System/Library/Frameworks/AVKit.framework/AVKit"
	avFoundationPath = "/System/Library/Frameworks/AVFoundation.framework/AVFoundation"
	appKitPath       = "/System/Library/Frameworks/AppKit.framework/AppKit"
	libObjCPath      = "/usr/lib/libobjc.A.dylib"

	nsWindowStyleMask             = 1 | 2 | 4 | 8 // titled, closable, miniaturizable, resizable
	nsBackingStoreBuffered        = 2
	nsFullScreenPrimary           = 1 << 7
	nsWindowTabbingModeDisallowed = 2
	avControlsStyleFloating       = 2
	avItemReady                   = 1
	avItemFailed                  = 2

	// playerWidth is the width the window opens at, its height following
	// the video's shape.
	playerWidth = 960
	// playerTick is how often the player tells where the video is.
	playerTick = 250 * time.Millisecond
)

type nsPoint struct{ X, Y float64 }
type nsSize struct{ Width, Height float64 }
type nsRect struct {
	Origin nsPoint
	Size   nsSize
}

// cmTime is Core Media's CMTime.
type cmTime struct {
	Value     int64
	Timescale int32
	Flags     uint32
	Epoch     int64
}

func (t cmTime) seconds() float64 {
	// Valid, and neither infinite nor indefinite.
	if t.Flags&1 == 0 || t.Flags&(4|8|16) != 0 || t.Timescale == 0 {
		return 0
	}
	return float64(t.Value) / float64(t.Timescale)
}

func cmSeconds(s float64) cmTime { return cmTime{Value: int64(s * 600), Timescale: 600, Flags: 1} }

// playerOptions are what the player plays, and what it tells. The
// functions run on the main thread.
type playerOptions struct {
	Path, Title string
	// Start is where to start, in seconds.
	Start float64
	// OnTick tells where the video is, and how long it is, while the
	// window is open.
	OnTick func(pos, dur float64)
	// OnClose tells where the video was as the window closed.
	OnClose func(pos, dur float64)
	// OnFail tells that AVFoundation could not read the file: the window
	// is closed.
	OnFail func()
}

type nativePlayer struct {
	o                    playerOptions
	win, player, item    objc.ID
	ready, sized, failed bool
	stop                 chan struct{}
}

var (
	playerOnce sync.Once
	playerErr  error
	poolPush   uintptr
	poolPop    uintptr
	// players are the windows open, by window. Main thread only.
	players = map[objc.ID]*nativePlayer{}
	// playerDelegate closes the players as their windows close.
	playerDelegate objc.ID
)

func objcSel(name string) objc.SEL { return objc.RegisterName(name) }

func objcClass(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

// loadPlayer loads AVKit and registers the windows' delegate, once.
func loadPlayer() error {
	playerOnce.Do(func() {
		for _, path := range []string{appKitPath, avFoundationPath, avKitPath} {
			if _, err := purego.Dlopen(path, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
				playerErr = fmt.Errorf("player: %w", err)
				return
			}
		}
		objcLib, err := purego.Dlopen(libObjCPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			playerErr = fmt.Errorf("player: %w", err)
			return
		}
		poolPush, _ = purego.Dlsym(objcLib, "objc_autoreleasePoolPush")
		poolPop, _ = purego.Dlsym(objcLib, "objc_autoreleasePoolPop")
		if poolPush == 0 || poolPop == 0 || objcClass("AVPlayerView") == 0 || objcClass("AVPlayer") == 0 {
			playerErr = fmt.Errorf("player: AVKit missing: %w", errors.ErrUnsupported)
			return
		}
		class, err := objc.RegisterClass("TubeShelfPlayerDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
			{Cmd: objcSel("windowWillClose:"), Fn: func(_ objc.ID, _ objc.SEL, note objc.ID) {
				if p := players[note.Send(objcSel("object"))]; p != nil {
					p.close()
				}
			}},
		})
		if err != nil {
			playerErr = fmt.Errorf("player: %w", err)
			return
		}
		playerDelegate = objc.ID(class).Send(objcSel("new"))
	})
	return playerErr
}

// withPool runs fn in an autorelease pool, on one thread.
func withPool(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	p, _, _ := purego.SyscallN(poolPush)
	defer purego.SyscallN(poolPop, p)
	fn()
}

func nsString(s string) objc.ID {
	b := append([]byte(s), 0)
	return objcClass("NSString").Send(objcSel("stringWithUTF8String:"), &b[0])
}

// focusPlayer brings the window playing path to the front, if one does.
// Main thread only.
func focusPlayer(path string) bool {
	for win, p := range players {
		if p.o.Path == path {
			withPool(func() { win.Send(objcSel("makeKeyAndOrderFront:"), objc.ID(0)) })
			return true
		}
	}
	return false
}

// openPlayer opens a window playing a video. Main thread only.
func openPlayer(o playerOptions) error {
	if _, err := os.Stat(o.Path); err != nil {
		return err
	}
	if err := loadPlayer(); err != nil {
		return err
	}
	p := &nativePlayer{o: o, stop: make(chan struct{})}
	withPool(func() {
		url := objcClass("NSURL").Send(objcSel("fileURLWithPath:"), nsString(o.Path))
		p.item = objcClass("AVPlayerItem").Send(objcSel("playerItemWithURL:"), url)
		p.player = objcClass("AVPlayer").Send(objcSel("alloc")).Send(objcSel("initWithPlayerItem:"), p.item)
		frame := nsRect{Size: nsSize{playerWidth, playerWidth * 9 / 16}}

		view := objcClass("AVPlayerView").Send(objcSel("alloc")).Send(objcSel("initWithFrame:"), frame)
		view.Send(objcSel("setControlsStyle:"), avControlsStyleFloating)
		view.Send(objcSel("setShowsFullScreenToggleButton:"), true)
		if objc.Send[bool](view, objcSel("respondsToSelector:"), objcSel("setAllowsPictureInPicturePlayback:")) {
			view.Send(objcSel("setAllowsPictureInPicturePlayback:"), true)
		}
		view.Send(objcSel("setPlayer:"), p.player)

		p.win = objcClass("NSWindow").Send(objcSel("alloc")).Send(objcSel("initWithContentRect:styleMask:backing:defer:"),
			frame, uint(nsWindowStyleMask), uint(nsBackingStoreBuffered), false)
		p.win.Send(objcSel("setReleasedWhenClosed:"), false)
		p.win.Send(objcSel("setTitle:"), nsString(o.Title))
		p.win.Send(objcSel("setRepresentedURL:"), url)
		p.win.Send(objcSel("setTabbingMode:"), nsWindowTabbingModeDisallowed)
		p.win.Send(objcSel("setCollectionBehavior:"), uint(nsFullScreenPrimary))
		p.win.Send(objcSel("setBackgroundColor:"), objcClass("NSColor").Send(objcSel("blackColor")))
		p.win.Send(objcSel("setContentMinSize:"), nsSize{320, 180})
		p.win.Send(objcSel("setContentView:"), view)
		view.Send(objcSel("release"))
		p.win.Send(objcSel("setDelegate:"), playerDelegate)
		p.win.Send(objcSel("center"))
		p.win.Send(objcSel("makeKeyAndOrderFront:"), objc.ID(0))
		p.win.Send(objcSel("makeFirstResponder:"), view)
		if o.Start <= 0 {
			p.player.Send(objcSel("play"))
		}
	})
	players[p.win] = p
	go func() {
		t := time.NewTicker(playerTick)
		defer t.Stop()
		for {
			select {
			case <-p.stop:
				return
			case <-t.C:
				mygo.RunOnMain(p.tick)
			}
		}
	}()
	return nil
}

// tick reads where the video is: once the file is read, it goes to where
// it starts and gives the window the video's shape. Main thread.
func (p *nativePlayer) tick() {
	if players[p.win] != p {
		return
	}
	var pos, dur float64
	failed := false
	withPool(func() {
		switch objc.Send[int](p.item, objcSel("status")) {
		case avItemFailed:
			failed = true
			return
		case avItemReady:
			if !p.ready {
				p.ready = true
				if p.o.Start > 0 {
					zero := cmTime{Timescale: 1, Flags: 1}
					p.player.Send(objcSel("seekToTime:toleranceBefore:toleranceAfter:"), cmSeconds(p.o.Start), zero, zero)
					p.player.Send(objcSel("play"))
				}
			}
		}
		if !p.sized {
			if size := objc.Send[nsSize](p.item, objcSel("presentationSize")); size.Width > 0 && size.Height > 0 {
				p.sized = true
				p.fit(size)
			}
		}
		pos = objc.Send[cmTime](p.player, objcSel("currentTime")).seconds()
		dur = objc.Send[cmTime](p.item, objcSel("duration")).seconds()
	})
	if failed {
		p.failed = true
		p.win.Send(objcSel("close"))
		if p.o.OnFail != nil {
			p.o.OnFail()
		}
		return
	}
	if p.ready && p.o.OnTick != nil {
		p.o.OnTick(pos, dur)
	}
}

// fit gives the window the video's shape, as wide as it opened, within
// the screen.
func (p *nativePlayer) fit(size nsSize) {
	w := float64(playerWidth)
	h := w * size.Height / size.Width
	if screen := p.win.Send(objcSel("screen")); screen != 0 {
		vis := objc.Send[nsRect](screen, objcSel("visibleFrame")).Size
		if k := math.Min(vis.Width*0.9/w, (vis.Height*0.9-28)/h); k < 1 {
			w, h = w*k, h*k
		}
	}
	p.win.Send(objcSel("setContentAspectRatio:"), size)
	if objc.Send[uint](p.win, objcSel("styleMask"))&(1<<14) == 0 { // not full screen
		p.win.Send(objcSel("setContentSize:"), nsSize{math.Round(w), math.Round(h)})
		p.win.Send(objcSel("center"))
	}
}

// close stops the video and frees the player, as its window closes.
func (p *nativePlayer) close() {
	if players[p.win] != p {
		return
	}
	delete(players, p.win)
	close(p.stop)
	var pos, dur float64
	withPool(func() {
		pos = objc.Send[cmTime](p.player, objcSel("currentTime")).seconds()
		dur = objc.Send[cmTime](p.item, objcSel("duration")).seconds()
		p.player.Send(objcSel("pause"))
		if view := p.win.Send(objcSel("contentView")); view != 0 {
			view.Send(objcSel("setPlayer:"), objc.ID(0))
		}
		p.player.Send(objcSel("replaceCurrentItemWithPlayerItem:"), objc.ID(0))
		p.player.Send(objcSel("release"))
		p.win.Send(objcSel("setDelegate:"), objc.ID(0))
	})
	// The window is closing: it goes once AppKit is done with it.
	win := p.win
	go mygo.RunOnMain(func() { withPool(func() { win.Send(objcSel("release")) }) })
	if p.o.OnClose != nil && !p.failed && p.ready {
		p.o.OnClose(pos, dur)
	}
}
