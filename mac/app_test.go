//go:build darwin

package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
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
	if err := tt.Click("已有配对码"); err != nil {
		t.Fatal(err)
	}
	if a.phase.Peek() != phaseWaitCode {
		t.Fatalf("phase %s after skip scan", a.phase.Peek())
	}
}
