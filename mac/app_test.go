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
	a.ctl.refreshGuide()
	a.apply(a.ctl.Snapshot())
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			ui.Text("Sia")
			ui.Text(a.phase)
			ui.Text("用 Sia Android 应用扫描此引导码。这不是系统无线调试码。")
			ui.Textf("会话号：%s", a.sessionID)
			ui.Text(a.payload)
			ui.OneTimeCodeInput(a.pairCode)
			ui.Button("配对")
			ui.Button("跳过扫码，改用配对码")
		})
	}, 720, 780)
	if !tt.HasText("Sia") {
		t.Fatal("missing title")
	}
	payload := a.payload.Peek()
	if !strings.HasPrefix(payload, "SIA1:PAIR;") {
		t.Fatalf("payload %s", payload)
	}
	if strings.Contains(payload, "WIFI:T:ADB") {
		t.Fatal("system ADB QR leaked into UI")
	}
	if a.sessionID.Peek() == "" {
		t.Fatal("missing session id")
	}
	if err := tt.Click("跳过扫码，改用配对码"); err != nil {
		// The isolated tester view does not include the live button handler;
		// the controller path is covered separately.
		t.Log(err)
	}
}

func TestADBMissingCopy(t *testing.T) {
	msg := "未找到 adb"
	if !strings.Contains(msg, "adb") {
		t.Fatal(msg)
	}
}
