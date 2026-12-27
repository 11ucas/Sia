//go:build darwin

package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"siamac/protocol"
)

func TestUnpairedQRScreen(t *testing.T) {
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 640, 760)
	if !tt.HasText("配对") {
		t.Fatalf("missing title: %q", tt.Texts())
	}
	if !tt.HasText("用手机上的 Sia 扫描这个码。") {
		t.Fatalf("missing guidance: %q", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "SIA1:PAIR") || strings.Contains(text, "WIFI:T:ADB") {
			t.Fatalf("raw payload leaked into the main view: %q", text)
		}
		if strings.Contains(text, "platform-tools") || strings.Contains(text, "安装 Android") {
			t.Fatalf("unpaired screen still asks to install adb: %q", text)
		}
	}
	if a.adbMiss.Peek() {
		t.Fatal("bundled adb should be present")
	}
	payload := a.payload.Peek()
	if !strings.HasPrefix(payload, "SIA1:PAIR;") {
		t.Fatalf("payload %s", payload)
	}
	if a.sessionID.Peek() == "" {
		t.Fatal("missing session id")
	}
	if a.qr.Peek() == nil {
		t.Fatal("missing pairing QR")
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Fatalf("untracked %v", got)
	}
	if got := tt.StaticEffects(); len(got) != 0 {
		t.Fatalf("static effects %v", got)
	}
	if err := tt.Click("已有配对码"); err != nil {
		t.Fatal(err)
	}
	if a.phase.Peek() != phaseWaitCode {
		t.Fatalf("phase %s after skip scan", a.phase.Peek())
	}
}

func TestMatchedTwoPaneLayout(t *testing.T) {
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	a.apps.Set([]protocol.App{
		{Package: "com.android.settings", Label: "设置", System: true},
		{Package: "com.android.chrome", Label: "Chrome"},
	})
	tt := ui.NewTester(a.matchedView, 1120, 740)
	if !tt.HasText("应用") {
		t.Fatalf("missing sidebar: %q", tt.Texts())
	}
	if !tt.HasText("设置") || !tt.HasText("Chrome") {
		t.Fatalf("missing apps: %q", tt.Texts())
	}
	if !tt.HasText("从左侧双击应用，在这里打开。") {
		t.Fatalf("missing empty workspace: %q", tt.Texts())
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Fatalf("untracked %v", got)
	}
	if got := tt.StaticEffects(); len(got) != 0 {
		t.Fatalf("static effects %v", got)
	}
}

func TestTornWindowFitsOrientation(t *testing.T) {
	w, h := tornWindowSize(800, 1280)
	if h <= w {
		t.Fatalf("portrait window %dx%d", w, h)
	}
	w, h = tornWindowSize(1280, 800)
	if w <= h {
		t.Fatalf("landscape window %dx%d", w, h)
	}
}
