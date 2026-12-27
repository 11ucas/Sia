//go:build darwin

package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func openTornWindow(a *app, tab Tab) *mygo.Window {
	width, height := tornWindowSize(tab.Width, tab.Height)
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:           tab.Label,
		Width:           width,
		Height:          height,
		MinWidth:        280,
		MinHeight:       360,
		DisableMaximize: true,
		TitleBarStyle:   mygo.TitleBarHiddenInset,
		TitleBarHeight:  36,
		Content:         ui.View(func() { a.tornView(tab.SessionID) }),
	})
	if tab.Width > 0 && tab.Height > 0 {
		win.SetAspectRatio(float64(tab.Width) / float64(tab.Height))
	}
	win.OnClosed(func() {
		if tw := a.torn[tab.SessionID]; tw != nil && tw.closing {
			return
		}
		a.ctl.CloseTab(tab.SessionID)
	})
	return win
}

func tornWindowSize(streamW, streamH int) (int, int) {
	if streamW <= 0 || streamH <= 0 {
		return 420, 760
	}
	if streamH >= streamW {
		h := 760
		w := h * streamW / streamH
		if w < 280 {
			w = 280
		}
		return w, h
	}
	w := 860
	h := w * streamH / streamW
	if h < 360 {
		h = 360
	}
	return w, h
}
