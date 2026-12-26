//go:build darwin

package main

import (
	_ "embed"
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/plugins/automation"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"spike/vt"
)

//go:embed assets/sample.h264
var sampleH264 []byte

//go:embed assets/sample.h265
var sampleH265 []byte

type app struct {
	codec  *ui.Signal[string]
	status *ui.Signal[string]
	h264   *ui.VideoPlayer
	hevc   *ui.VideoPlayer
	e264   *vtEngine
	e265   *vtEngine
}

func newApp() (*app, error) {
	e264, err := newVTEngine(vt.H264, sampleH264)
	if err != nil {
		return nil, fmt.Errorf("h264 engine: %w", err)
	}
	e265, err := newVTEngine(vt.HEVC, sampleH265)
	if err != nil {
		_ = e264.Close()
		return nil, fmt.Errorf("hevc engine: %w", err)
	}
	p264 := ui.NewEngineVideoPlayer(e264)
	p265 := ui.NewEngineVideoPlayer(e265)
	p264.SetMuted(true).SetLoop(true)
	p265.SetMuted(true).SetLoop(true)
	return &app{
		codec:  ui.NewSignal("h264"),
		status: ui.NewSignal("starting VideoToolbox decode"),
		h264:   p264,
		hevc:   p265,
		e264:   e264,
		e265:   e265,
	}, nil
}

var (
	page  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8), s.Padding(12))
	title = s.Of(s.FontSize(18), s.FontWeight(s.Bold))
	muted = s.TextColor(s.Palette.TextMuted)
)

func (a *app) view() {
	c := ui.Current()
	ui.Column().Style(page).Children(func() {
		ui.Text("Sia Mac spike · VideoToolbox → MyGo").Style(title)
		ui.Text(a.status).Style(muted)
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button("H.264").OnClick(func() { a.codec.Set("h264") })
			ui.Button("HEVC").OnClick(func() { a.codec.Set("hevc") })
		})
		ui.Show(func() bool { return a.codec.Get() == "h264" }, func() {
			ui.Video(a.h264).Fit(ui.Contain).Style(s.Width(s.Fill), s.Grow(1))
		}, func() {
			ui.Video(a.hevc).Fit(ui.Contain).Style(s.Width(s.Fill), s.Grow(1))
		})
	})
	go func() {
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		for range t.C {
			eng := a.e264
			if a.codec.Peek() == "hevc" {
				eng = a.e265
			}
			text := eng.stats()
			c.Post(func() { a.status.Set(text) })
		}
	}()
}

func main() {
	a, err := newApp()
	if err != nil {
		log.Fatal(err)
	}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:     "Sia Mac spike",
			Width:     800,
			Height:    520,
			MinWidth:  480,
			MinHeight: 320,
			Content:   ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
