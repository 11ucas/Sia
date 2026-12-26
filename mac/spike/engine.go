//go:build darwin

package main

import (
	"fmt"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"spike/vt"
)

// vtEngine is a ui.VideoEngine that hardware-decodes Annex-B packets with
// VideoToolbox and hands each CVPixelBuffer to ui.Video. Interval is 0, so
// the window is woken as each picture comes due rather than paced to a
// nominal frame rate.
type vtEngine struct {
	mu       sync.Mutex
	wake     func()
	codec    vt.Codec
	stream   *vt.Stream
	dec      *vt.Decoder
	playing  bool
	loop     bool
	closed   bool
	state    ui.VideoState
	err      error
	index    int
	shown    uintptr
	latest   *vt.Frame
	picture  ui.VideoPicture
	decoded  int
	started  time.Time
	hardware bool
	stop     chan struct{}
}

func newVTEngine(codec vt.Codec, annexb []byte) (*vtEngine, error) {
	stream, err := vt.ParseAnnexB(annexb, codec)
	if err != nil {
		return nil, err
	}
	dec, err := vt.NewDecoder(codec, stream)
	if err != nil {
		return nil, err
	}
	e := &vtEngine{
		codec:    codec,
		stream:   stream,
		dec:      dec,
		loop:     true,
		state:    ui.VideoLoading,
		hardware: dec.Hardware(),
		stop:     make(chan struct{}),
	}
	go e.loopDecode()
	return e, nil
}

func (e *vtEngine) loopDecode() {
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
		if !e.playing {
			e.mu.Unlock()
			time.Sleep(2 * time.Millisecond)
			continue
		}
		if e.index >= len(e.stream.Units) {
			if e.loop {
				e.index = 0
			} else {
				e.state = ui.VideoEnded
				e.playing = false
				wake := e.wake
				e.mu.Unlock()
				if wake != nil {
					wake()
				}
				continue
			}
		}
		au := e.stream.Units[e.index]
		dec := e.dec
		e.mu.Unlock()

		frame, err := dec.Decode(au)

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
			e.playing = false
			wake := e.wake
			e.mu.Unlock()
			if wake != nil {
				wake()
			}
			return
		}
		if e.latest != nil {
			e.latest.Release()
		}
		e.latest = frame
		e.picture = video.PicturePixelBuffer(frame.PixelBuffer)
		e.shown = frame.PixelBuffer
		e.decoded++
		e.index++
		if e.state == ui.VideoLoading {
			e.state = ui.VideoReady
			e.started = time.Now()
		}
		wake := e.wake
		e.mu.Unlock()
		if wake != nil {
			wake()
		}
	}
}

func (e *vtEngine) SetWake(wake func()) {
	e.mu.Lock()
	e.wake = wake
	ready := e.latest != nil
	e.mu.Unlock()
	if wake != nil && ready {
		wake()
	}
}

func (e *vtEngine) Frame(t time.Time) (ui.VideoPicture, bool, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.latest == nil {
		return ui.VideoPicture{}, false, false
	}
	changed := e.shown != 0
	e.shown = 0
	return e.picture, changed, true
}

func (e *vtEngine) Interval() time.Duration { return 0 }

func (e *vtEngine) State() (ui.VideoState, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state, e.err
}

func (e *vtEngine) Size() (int, int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.latest != nil {
		return e.latest.Width, e.latest.Height
	}
	return 0, 0
}

func (e *vtEngine) Duration() time.Duration {
	return time.Duration(len(e.stream.Units)) * time.Second / 60
}

func (e *vtEngine) Position() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	return time.Duration(e.index) * time.Second / 60
}

func (e *vtEngine) Play() {
	e.mu.Lock()
	e.playing = true
	if e.state == ui.VideoEnded {
		e.state = ui.VideoReady
		e.index = 0
	}
	e.mu.Unlock()
}

func (e *vtEngine) Pause() {
	e.mu.Lock()
	e.playing = false
	e.mu.Unlock()
}

func (e *vtEngine) Seek(d time.Duration) {
	e.mu.Lock()
	i := int(d * 60 / time.Second)
	if i < 0 {
		i = 0
	}
	if i > len(e.stream.Units) {
		i = len(e.stream.Units)
	}
	e.index = i
	e.mu.Unlock()
}

func (e *vtEngine) SetLoop(loop bool) {
	e.mu.Lock()
	e.loop = loop
	e.mu.Unlock()
}

func (e *vtEngine) SetRate(float64)   {}
func (e *vtEngine) SetVolume(float64) {}
func (e *vtEngine) SetMuted(bool)     {}

func (e *vtEngine) Close() error {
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

func (e *vtEngine) stats() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	fps := 0.0
	if !e.started.IsZero() {
		if dt := time.Since(e.started).Seconds(); dt > 0 {
			fps = float64(e.decoded) / dt
		}
	}
	hw := "software"
	if e.hardware {
		hw = "hardware"
	}
	w, h := 0, 0
	if e.latest != nil {
		w, h = e.latest.Width, e.latest.Height
	}
	return fmt.Sprintf("%s %s %dx%d  frames %d  %.0f fps  uncapped", e.codec, hw, w, h, e.decoded, fps)
}

var _ ui.VideoEngine = (*vtEngine)(nil)
