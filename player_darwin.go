//go:build darwin && !ios

package main

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"
	"unicode"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	// It has the windows show views of the platform (ui.NativeView).
	_ "github.com/egoist/mygo/native"
)

// The Mac's side of the player: AVFoundation's AVPlayer, whose layer a
// view of the window shows under what MyGo draws, the controls. It is made
// through the Objective-C runtime with purego, as MyGo's plugins do.

const (
	avKitPath        = "/System/Library/Frameworks/AVKit.framework/AVKit"
	avFoundationPath = "/System/Library/Frameworks/AVFoundation.framework/AVFoundation"
	appKitPath       = "/System/Library/Frameworks/AppKit.framework/AppKit"
	libObjCPath      = "/usr/lib/libobjc.A.dylib"

	avItemReady  = 1
	avItemFailed = 2
)

type nsSize struct{ Width, Height float64 }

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

// avEngine plays a file. Main thread only.
type avEngine struct {
	player, item objc.ID
	rate         float32
	closed       bool
	quiet        objc.ID // plays silence, for the sound output to stay on
	quietOn      bool
	linger       lingering
}

// nativeVideo is the view showing the video. There is one, which goes from
// a window to the other: a window keeps the views it showed until it closes.
type nativeVideo struct{ view, layer, pip objc.ID }

func (v *nativeVideo) NativeView() uintptr { return uintptr(v.view) }

var (
	playerOnce  sync.Once
	playerErr   error
	poolPush    uintptr
	poolPop     uintptr
	legible     objc.ID // AVMediaCharacteristicLegible
	forcedOnly  objc.ID // AVMediaCharacteristicContainsOnlyForcedSubtitles
	nativeStage *nativeVideo
)

func objcSel(name string) objc.SEL { return objc.RegisterName(name) }

func objcClass(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

// loadPlayer loads AVKit and makes the view, once.
func loadPlayer() error {
	playerOnce.Do(func() {
		var avf uintptr
		for _, path := range []string{appKitPath, avKitPath, avFoundationPath} {
			lib, err := purego.Dlopen(path, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
			if err != nil {
				playerErr = fmt.Errorf("player: %w", err)
				return
			}
			avf = lib
		}
		objcLib, err := purego.Dlopen(libObjCPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			playerErr = fmt.Errorf("player: %w", err)
			return
		}
		poolPush, _ = purego.Dlsym(objcLib, "objc_autoreleasePoolPush")
		poolPop, _ = purego.Dlsym(objcLib, "objc_autoreleasePoolPop")
		if poolPush == 0 || poolPop == 0 || objcClass("AVPlayerLayer") == 0 || objcClass("AVPlayer") == 0 {
			playerErr = fmt.Errorf("player: AVFoundation missing: %w", errors.ErrUnsupported)
			return
		}
		if sym, err := purego.Dlsym(avf, "AVMediaCharacteristicLegible"); err == nil {
			legible = **(**objc.ID)(unsafe.Pointer(&sym))
		}
		if sym, err := purego.Dlsym(avf, "AVMediaCharacteristicContainsOnlyForcedSubtitles"); err == nil {
			forcedOnly = **(**objc.ID)(unsafe.Pointer(&sym))
		}
		withPool(func() {
			v := &nativeVideo{}
			v.layer = objcClass("AVPlayerLayer").Send(objcSel("new"))
			black := objcClass("NSColor").Send(objcSel("blackColor")).Send(objcSel("CGColor"))
			v.layer.Send(objcSel("setBackgroundColor:"), black)
			v.view = objcClass("NSView").Send(objcSel("new"))
			v.view.Send(objcSel("setLayer:"), v.layer)
			v.view.Send(objcSel("setWantsLayer:"), true)
			if pip := objcClass("AVPictureInPictureController"); pip != 0 && objc.Send[bool](pip, objcSel("isPictureInPictureSupported")) {
				v.pip = pip.Send(objcSel("alloc")).Send(objcSel("initWithPlayerLayer:"), v.layer)
			}
			nativeStage = v
		})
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

// openEngine reads a video, which plays once asked to.
var openEngine = func(path string) (videoEngine, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	if err := loadPlayer(); err != nil {
		return nil, err
	}
	e := &avEngine{rate: 1}
	withPool(func() {
		url := objcClass("NSURL").Send(objcSel("fileURLWithPath:"), nsString(path))
		e.item = objcClass("AVPlayerItem").Send(objcSel("playerItemWithURL:"), url).Send(objcSel("retain"))
		e.player = objcClass("AVPlayer").Send(objcSel("alloc")).Send(objcSel("initWithPlayerItem:"), e.item)
		nativeStage.layer.Send(objcSel("setPlayer:"), e.player)
		if class := objcClass("AVAudioPlayer"); class != 0 {
			wav := silence()
			data := objcClass("NSData").Send(objcSel("dataWithBytes:length:"), &wav[0], len(wav))
			e.quiet = class.Send(objcSel("alloc")).Send(objcSel("initWithData:error:"), data, uintptr(0))
			e.quiet.Send(objcSel("setNumberOfLoops:"), -1)
		}
	})
	return e, nil
}

func (e *avEngine) Stage() ui.PlatformView { return nativeStage }

func (e *avEngine) State() videoState {
	var st videoState
	withPool(func() {
		switch objc.Send[int](e.item, objcSel("status")) {
		case avItemFailed:
			st.Failed = true
			return
		case avItemReady:
			st.Ready = true
		}
		st.Playing = objc.Send[float32](e.player, objcSel("rate")) != 0
		st.Pos = objc.Send[cmTime](e.player, objcSel("currentTime")).seconds()
		st.Dur = objc.Send[cmTime](e.item, objcSel("duration")).seconds()
		size := objc.Send[nsSize](e.item, objcSel("presentationSize"))
		st.Width, st.Height = size.Width, size.Height
		e.keepSound(e.linger.on(st.Playing, time.Now()))
	})
	return st
}

// keepSound plays silence, or stops.
func (e *avEngine) keepSound(on bool) {
	if e.closed || e.quiet == 0 || on == e.quietOn {
		return
	}
	e.quietOn = on
	if on {
		e.quiet.Send(objcSel("play"))
	} else {
		e.quiet.Send(objcSel("stop"))
	}
}

func (e *avEngine) Play() {
	withPool(func() { e.player.Send(objcSel("setRate:"), e.rate) })
}

func (e *avEngine) Pause() {
	withPool(func() { e.player.Send(objcSel("pause")) })
}

func (e *avEngine) Seek(pos float64) {
	withPool(func() {
		zero := cmTime{Timescale: 1, Flags: 1}
		e.player.Send(objcSel("seekToTime:toleranceBefore:toleranceAfter:"), cmSeconds(pos), zero, zero)
	})
}

// SeekNear lets AVFoundation take the frame it reads the fastest.
func (e *avEngine) SeekNear(pos float64) {
	withPool(func() { e.player.Send(objcSel("seekToTime:"), cmSeconds(pos)) })
}

// SetRate changes the speed, without playing a video paused.
func (e *avEngine) SetRate(rate float64) {
	e.rate = float32(rate)
	withPool(func() {
		// Picture in Picture's own play button takes the default rate.
		e.player.Send(objcSel("setDefaultRate:"), e.rate)
		if objc.Send[float32](e.player, objcSel("rate")) != 0 {
			e.player.Send(objcSel("setRate:"), e.rate)
		}
	})
}

func (e *avEngine) SetVolume(v float64) {
	withPool(func() { e.player.Send(objcSel("setVolume:"), float32(v)) })
}

// subtitles are the file's subtitle tracks, and their group. AVFoundation
// doubles each with one of its forced lines alone, which are left out.
func (e *avEngine) subtitles() (group, options objc.ID, n int) {
	if legible == 0 {
		return
	}
	asset := e.item.Send(objcSel("asset"))
	if group = asset.Send(objcSel("mediaSelectionGroupForMediaCharacteristic:"), legible); group != 0 {
		options = group.Send(objcSel("options"))
		if forcedOnly != 0 {
			without := objcClass("NSArray").Send(objcSel("arrayWithObject:"), forcedOnly)
			options = objcClass("AVMediaSelectionGroup").Send(objcSel("mediaSelectionOptionsFromArray:withoutMediaCharacteristics:"), options, without)
		}
		n = objc.Send[int](options, objcSel("count"))
	}
	return
}

// Subtitles names the subtitle tracks, and tells the one shown, -1 for none.
func (e *avEngine) Subtitles() (names []string, shown int) {
	shown = -1
	withPool(func() {
		group, options, n := e.subtitles()
		if n == 0 {
			return
		}
		cur := e.item.Send(objcSel("currentMediaSelection")).Send(objcSel("selectedMediaOptionInMediaSelectionGroup:"), group)
		french := objcClass("NSLocale").Send(objcSel("localeWithLocaleIdentifier:"), nsString("fr"))
		for i := range n {
			o := options.Send(objcSel("objectAtIndex:"), i)
			name := []rune(goString(o.Send(objcSel("displayNameWithLocale:"), french)))
			if len(name) > 0 {
				name[0] = unicode.ToUpper(name[0])
			}
			names = append(names, string(name))
			if cur != 0 && objc.Send[bool](o, objcSel("isEqual:"), cur) {
				shown = i
			}
		}
	})
	return
}

func (e *avEngine) ShowSubtitles(i int) {
	withPool(func() {
		group, options, n := e.subtitles()
		if n == 0 {
			return
		}
		var o objc.ID
		if i >= 0 && i < n {
			o = options.Send(objcSel("objectAtIndex:"), i)
		}
		e.item.Send(objcSel("selectMediaOption:inMediaSelectionGroup:"), o, group)
	})
}

func (e *avEngine) CanFloat() bool { return nativeStage.pip != 0 }

// Float puts the video in a small window over the others, Picture in
// Picture, or back.
func (e *avEngine) Float() {
	withPool(func() {
		if objc.Send[bool](nativeStage.pip, objcSel("isPictureInPictureActive")) {
			nativeStage.pip.Send(objcSel("stopPictureInPicture"))
		} else {
			nativeStage.pip.Send(objcSel("startPictureInPicture"))
		}
	})
}

func (e *avEngine) Close() {
	if e.closed {
		return
	}
	e.closed = true
	withPool(func() {
		e.quiet.Send(objcSel("stop"))
		e.quiet.Send(objcSel("release"))
		e.player.Send(objcSel("pause"))
		// The next video's player may be there already.
		if nativeStage.layer.Send(objcSel("player")) == e.player {
			if nativeStage.pip != 0 && objc.Send[bool](nativeStage.pip, objcSel("isPictureInPictureActive")) {
				nativeStage.pip.Send(objcSel("stopPictureInPicture"))
			}
			nativeStage.layer.Send(objcSel("setPlayer:"), objc.ID(0))
		}
		e.player.Send(objcSel("replaceCurrentItemWithPlayerItem:"), objc.ID(0))
		e.player.Send(objcSel("release"))
		e.item.Send(objcSel("release"))
	})
}

// keepShape has a window keep the video's shape as it is resized.
func keepShape(w *mygo.Window, width, height float64) {
	withPool(func() {
		objc.ID(w.NativeHandle()).Send(objcSel("setContentAspectRatio:"), nsSize{width, height})
	})
}

func goString(s objc.ID) string {
	if s == 0 {
		return ""
	}
	return objc.Send[string](s, objcSel("UTF8String"))
}

// uptime is for how long the Mac has been on, in seconds, as events tell
// their time. No video may have been played yet, nor withPool be ready: it
// and eventTime run in the main thread's own pool.
func uptime() float64 {
	return objc.Send[float64](objcClass("NSProcessInfo").Send(objcSel("processInfo")), objcSel("systemUptime"))
}

// eventTime is when the event being handled happened.
func eventTime() float64 {
	ev := objcClass("NSApplication").Send(objcSel("sharedApplication")).Send(objcSel("currentEvent"))
	if ev == 0 {
		return 0
	}
	return objc.Send[float64](ev, objcSel("timestamp"))
}
