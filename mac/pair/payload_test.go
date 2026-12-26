package pair

import (
	"strings"
	"testing"
	"time"
)

func TestGuidePayloadRoundTrip(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	g, err := NewGuide("Lucas MacBook", now)
	if err != nil {
		t.Fatal(err)
	}
	p := g.Payload()
	if strings.HasPrefix(p, SystemADB) || strings.Contains(p, "WIFI:") {
		t.Fatalf("guide must not be a system ADB QR: %s", p)
	}
	if !strings.HasPrefix(p, "SIA1:PAIR;N:Lucas-MacBook;I:") {
		t.Fatalf("payload %s", p)
	}
	if !strings.HasSuffix(p, ";;") {
		t.Fatalf("payload missing terminator: %s", p)
	}
	got, err := Parse(p, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.MacName != "Lucas-MacBook" || got.SessionID != g.SessionID {
		t.Fatalf("parsed %+v", got)
	}
}

func TestParseRejectsSystemADBAndExpiry(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	if _, err := Parse("WIFI:T:ADB;S:studio-abc;P:secret;;", now); err == nil {
		t.Fatal("expected WIFI:T:ADB rejection")
	}
	expired := "SIA1:PAIR;N:Mac;I:ABCDEFGHJK;E:1;;"
	if _, err := Parse(expired, now); err == nil {
		t.Fatal("expected expiry rejection")
	}
}

func TestSanitizeAndCode(t *testing.T) {
	if SanitizeName("  a;b:c d  ") != "a-b-c-d" {
		t.Fatalf("sanitize %q", SanitizeName("  a;b:c d  "))
	}
	if !ValidPairingCode("123456") || ValidPairingCode("12345") || ValidPairingCode("12345a") {
		t.Fatal("pairing code validation")
	}
}
