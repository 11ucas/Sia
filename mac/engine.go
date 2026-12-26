//go:build darwin

package main

import (
	"fmt"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"siamac/vt"
)

// liveEngine hardware-decodes Annex-B frames from a helper stream.
type liveEngine struct {
	mu       sync.Mutex
	wake     func()
	codec    vt.Codec
	dec      *vt.Decoder
	playing  bool
	closed   bool
	state    ui.VideoState
	err      error
	latest   *vt.Frame
	picture  ui.VideoPicture
	shown    uintptr
	decoded  int
	hardware bool
	pending  [][]byte
	stop     chan struct{}
}

func newLiveEngine() *liveEngine {
	e := &liveEngine{
		state: ui.VideoLoading,
		stop:  make(chan struct{}),
	}
	go e.loop()
	return e
}

func (e *liveEngine) SetConfig(codec vt.Codec, config []byte) error {
	stream, err := vt.StreamFromConfig(config, codec)
	if err != nil {
		return err
	}
	dec, err := vt.NewDecoder(codec, stream)
	if err != nil {
		return err
	}
	e.mu.Lock()
	old := e.dec
	e.dec = dec
	e.codec = codec
	e.hardware = dec.Hardware()
	e.state = ui.VideoLoading
	e.err = nil
	e.mu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	return nil
}

func (e *liveEngine) PushAnnexB(au []byte) {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.pending = append(e.pending, append([]byte(nil), au...))
	if len(e.pending) > 2 {
		e.pending = e.pending[len(e.pending)-2:]
	}
	e.mu.Unlock()
}

func (e *liveEngine) loop() {
	for {
		select {
		case <-e.stop:
			return
		default:
		}
		e.mu.Lock()
		if e.closed {
			e.mu.Unlock()
			return
		}
		if !e.playing || e.dec == nil || len(e.pending) == 0 {
			e.mu.Unlock()
			time.Sleep(2 * time.Millisecond)
			continue
		}
		raw := e.pending[0]
		e.pending = e.pending[1:]
		dec := e.dec
		codec := e.codec
		e.mu.Unlock()

		au, err := vt.AccessUnitFromAnnexB(raw, codec)
		var frame *vt.Frame
		if err == nil {
			frame, err = dec.Decode(au)
		}

		e.mu.Lock()
		if e.closed {
			e.mu.Unlock()
			if frame != nil {
				frame.Release()
			}
			return
		}
		if err != nil {
			e.err = err
			e.state = ui.VideoFailed
			wake := e.wake
			e.mu.Unlock()
			if wake != nil {
				wake()
			}
			continue
		}
		if e.latest != nil {
			e.latest.Release()
		}
		e.latest = frame
		e.picture = video.PicturePixelBuffer(frame.PixelBuffer)
		e.shown = frame.PixelBuffer
		e.decoded++
		e.state = ui.VideoReady
		wake := e.wake
		e.mu.Unlock()
		if wake != nil {
			wake()
		}
	}
}

func (e *liveEngine) SetWake(wake func()) {
	e.mu.Lock()
	e.wake = wake
	ready := e.latest != nil
	e.mu.Unlock()
	if wake != nil && ready {
		wake()
	}
}

func (e *liveEngine) Frame(t time.Time) (ui.VideoPicture, bool, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.latest == nil {
		return ui.VideoPicture{}, false, false
	}
	changed := e.shown != 0
	e.shown = 0
	return e.picture, changed, true
}

func (e *liveEngine) Interval() time.Duration { return 0 }

func (e *liveEngine) State() (ui.VideoState, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state, e.err
}

func (e *liveEngine) Size() (int, int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.latest != nil {
		return e.latest.Width, e.latest.Height
	}
	return 0, 0
}

func (e *liveEngine) Duration() time.Duration { return 0 }
func (e *liveEngine) Position() time.Duration { return 0 }

func (e *liveEngine) Play() {
	e.mu.Lock()
	e.playing = true
	e.mu.Unlock()
}

func (e *liveEngine) Pause() {
	e.mu.Lock()
	e.playing = false
	e.mu.Unlock()
}

func (e *liveEngine) Seek(time.Duration) {}
func (e *liveEngine) SetLoop(bool)       {}
func (e *liveEngine) SetRate(float64)    {}
func (e *liveEngine) SetVolume(float64)  {}
func (e *liveEngine) SetMuted(bool)      {}

func (e *liveEngine) Close() error {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return nil
	}
	e.closed = true
	e.playing = false
	close(e.stop)
	dec := e.dec
	latest := e.latest
	e.dec, e.latest = nil, nil
	e.mu.Unlock()
	if latest != nil {
		latest.Release()
	}
	if dec != nil {
		return dec.Close()
	}
	return nil
}

func (e *liveEngine) HasPicture() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.latest != nil
}

func (e *liveEngine) stats() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	hw := "software"
	if e.hardware {
		hw = "hardware"
	}
	w, h := 0, 0
	if e.latest != nil {
		w, h = e.latest.Width, e.latest.Height
	}
	return fmt.Sprintf("%s %s %dx%d frames %d", e.codec, hw, w, h, e.decoded)
}

var _ ui.VideoEngine = (*liveEngine)(nil)
