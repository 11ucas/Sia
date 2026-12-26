//go:build darwin

package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func openVideoWindow(a *app) {
	mygo.NewWindow(mygo.WindowOptions{
		Title:     "Sia 画面",
		Width:     800,
		Height:    520,
		MinWidth:  480,
		MinHeight: 320,
		Content:   ui.View(a.videoView),
	})
}
