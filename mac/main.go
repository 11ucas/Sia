//go:build darwin

package main

import (
	"log"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/plugins/automation"
	"github.com/egoist/mygo/ui"
)

func main() {
	a, err := newApp()
	if err != nil {
		log.Fatal(err)
	}
	mygo.App.WhenReady(func() {
		a.mainWin = mygo.NewWindow(mygo.WindowOptions{
			Title:          "Sia",
			Width:          640,
			Height:         760,
			MinWidth:       480,
			MinHeight:      560,
			TitleBarStyle:  mygo.TitleBarHiddenInset,
			TitleBarHeight: 36,
			Content:        ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
