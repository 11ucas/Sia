//go:build darwin

package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestView(t *testing.T) {
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 800, 520)
	if err := tt.Click("HEVC"); err != nil {
		t.Fatal(err)
	}
	if a.codec.Peek() != "hevc" {
		t.Fatalf("codec %q after HEVC click", a.codec.Peek())
	}
	if err := tt.Click("H.264"); err != nil {
		t.Fatal(err)
	}
	if a.codec.Peek() != "h264" {
		t.Fatalf("codec %q after H.264 click", a.codec.Peek())
	}
}
