package main

import (
	"strings"
	"testing"

	"siamac/pair"
	"siamac/protocol"
)

func TestUnpairedSnapshotHasSiaGuide(t *testing.T) {
	c := newController()
	c.refreshGuide()
	s := c.Snapshot()
	if s.Payload == "" || s.SessionID == "" || len(s.QRPNG) == 0 {
		t.Fatalf("missing guide: %+v", s)
	}
	if strings.HasPrefix(s.Payload, pair.SystemADB) || strings.Contains(s.Payload, "WIFI:T:ADB") {
		t.Fatalf("must not show system ADB QR: %s", s.Payload)
	}
	if !strings.HasPrefix(s.Payload, "SIA1:PAIR;") {
		t.Fatalf("payload %s", s.Payload)
	}
	if s.Phase != phaseWaitScan && s.Phase != phaseWaitWireless {
		t.Fatalf("phase %s", s.Phase)
	}
}

func TestPairRejectsBadCode(t *testing.T) {
	c := newController()
	c.PairWithCode("12")
	if !strings.Contains(c.Snapshot().Detail, "6 位") {
		t.Fatalf("detail %s", c.Snapshot().Detail)
	}
}

func TestOpenAppWithoutHelper(t *testing.T) {
	c := newController()
	c.OpenApp("com.android.settings")
	if !strings.Contains(c.Snapshot().OpenNote, "OPEN_SESSION") {
		t.Fatalf("%s", c.Snapshot().OpenNote)
	}
}

func TestSessionOpenedTearOffAndReorder(t *testing.T) {
	c := newController()
	c.sessions = map[uint32]*liveSession{}
	c.snap.Apps = []protocol.App{
		{Package: "com.android.settings", Label: "设置"},
		{Package: "com.android.chrome", Label: "Chrome"},
	}
	c.pending = []string{"com.android.settings", "com.android.chrome"}
	c.handleFrame(protocol.Frame{
		Type:      protocol.TypeSESSIONOPENED,
		SessionID: 1,
		Payload:   protocol.EncodeSessionOpened(protocol.SessionOpened{DisplayID: 2, Width: 800, Height: 1280, DPI: 240}),
	})
	c.handleFrame(protocol.Frame{
		Type:      protocol.TypeSESSIONOPENED,
		SessionID: 2,
		Payload:   protocol.EncodeSessionOpened(protocol.SessionOpened{DisplayID: 3, Width: 1280, Height: 800, DPI: 240}),
	})
	tabs := c.Snapshot().Tabs
	if len(tabs) != 2 || tabs[0].Label != "设置" || tabs[1].Label != "Chrome" {
		t.Fatalf("tabs %+v", tabs)
	}
	c.ReorderTabs(0, 2)
	if c.Snapshot().Tabs[0].SessionID != 2 || c.Snapshot().Tabs[1].SessionID != 1 {
		t.Fatalf("reorder %+v", c.Snapshot().Tabs)
	}
	c.TearOff(1)
	tabs = c.Snapshot().Tabs
	if len(tabs) != 2 || !tabs[1].TornOff || tabs[0].TornOff {
		t.Fatalf("tear off %+v", tabs)
	}
}

func TestVideoFramesStayOnTheirSession(t *testing.T) {
	c := newController()
	c.sessions = map[uint32]*liveSession{
		1: {tab: Tab{SessionID: 1, Package: "com.android.settings", Label: "设置"}},
		2: {tab: Tab{SessionID: 2, Package: "com.android.chrome", Label: "Chrome"}},
	}
	c.order = []uint32{1, 2}
	c.handleFrame(protocol.Frame{
		Type:      protocol.TypeVIDEOFRAME,
		SessionID: 1,
		Payload:   protocol.EncodeVideoFrame(protocol.VideoFrame{PTSus: 1, NAL: []byte{0x00, 0x00, 0x00, 0x01, 0x65, 0x11}}),
	})
	c.handleFrame(protocol.Frame{
		Type:      protocol.TypeVIDEOFRAME,
		SessionID: 2,
		Payload:   protocol.EncodeVideoFrame(protocol.VideoFrame{PTSus: 2, NAL: []byte{0x00, 0x00, 0x00, 0x01, 0x65, 0x22}}),
	})
	_, _, frames1 := c.TakeVideo(1)
	_, _, frames2 := c.TakeVideo(2)
	if len(frames1) != 1 || frames1[0][5] != 0x11 {
		t.Fatalf("session 1 frames %+v", frames1)
	}
	if len(frames2) != 1 || frames2[0][5] != 0x22 {
		t.Fatalf("session 2 frames %+v", frames2)
	}
	_, _, again := c.TakeVideo(1)
	if len(again) != 0 {
		t.Fatalf("session 1 frames leaked after take: %+v", again)
	}
}

func TestOpenAppFocusesExistingAndCapsSessions(t *testing.T) {
	c := newController()
	c.sessions = map[uint32]*liveSession{
		1: {tab: Tab{SessionID: 1, Package: "com.android.settings", Label: "设置"}},
	}
	c.order = []uint32{1}
	c.OpenApp("com.android.settings")
	if c.Snapshot().FocusPackage != "com.android.settings" {
		t.Fatalf("focus %s", c.Snapshot().FocusPackage)
	}
	c.sessions[2] = &liveSession{tab: Tab{SessionID: 2, Package: "a"}}
	c.sessions[3] = &liveSession{tab: Tab{SessionID: 3, Package: "b"}}
	c.sessions[4] = &liveSession{tab: Tab{SessionID: 4, Package: "c"}}
	c.OpenApp("com.android.chrome")
	if !strings.Contains(c.Snapshot().OpenNote, "4") {
		t.Fatalf("cap note %s", c.Snapshot().OpenNote)
	}
}
