package main

import (
	"strings"
	"testing"

	"siamac/pair"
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
