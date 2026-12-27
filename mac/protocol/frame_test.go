package protocol

import (
	"bytes"
	"testing"
)

func TestFrameRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	in := Frame{Type: TypeLISTAPPS, Seq: 1, Payload: nil}
	if err := WriteFrame(&buf, in); err != nil {
		t.Fatal(err)
	}
	out, err := ReadFrame(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if out.Type != TypeLISTAPPS || out.Seq != 1 {
		t.Fatalf("%+v", out)
	}
}

func TestHelloAndAppList(t *testing.T) {
	var tok [32]byte
	tok[0] = 9
	h := Hello{ProtocolMin: 1, ProtocolMax: 1, Token: tok, ClientName: "SiaMac", Caps: CapHEVC}
	got, err := DecodeHello(EncodeHello(h))
	if err != nil {
		t.Fatal(err)
	}
	if got.ClientName != "SiaMac" || got.Token[0] != 9 {
		t.Fatalf("%+v", got)
	}
	apps := []App{{Package: "com.android.settings", Label: "Settings", System: true}}
	decoded, err := DecodeAppList(EncodeAppList(apps))
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded) != 1 || decoded[0].Package != apps[0].Package || !decoded[0].System {
		t.Fatalf("%+v", decoded)
	}
	open := DefaultOpenSession("com.android.settings")
	back, err := DecodeOpenSession(EncodeOpenSession(open))
	if err != nil {
		t.Fatal(err)
	}
	if back.Package != open.Package || back.Width != 1280 {
		t.Fatalf("%+v", back)
	}
	icon := AppIcon{Package: "com.android.settings", PNG: []byte{0x89, 0x50, 0x4e, 0x47}}
	gotIcon, err := DecodeAppIcon(EncodeAppIcon(icon))
	if err != nil {
		t.Fatal(err)
	}
	if gotIcon.Package != icon.Package || len(gotIcon.PNG) != 4 {
		t.Fatalf("%+v", gotIcon)
	}
	pkg, err := DecodeGetAppIcon(EncodeGetAppIcon("com.android.settings"))
	if err != nil || pkg != "com.android.settings" {
		t.Fatalf("get icon %s %v", pkg, err)
	}
	opened, err := DecodeSessionOpened(EncodeSessionOpened(SessionOpened{DisplayID: 7, Width: 800, Height: 1280, DPI: 240}))
	if err != nil || opened.Width != 800 || opened.Height != 1280 {
		t.Fatalf("%+v %v", opened, err)
	}
	ev, err := DecodeDisplayEvent(EncodeDisplayEvent(DisplayEvent{Reason: DisplayRotation, Rotation: 1, Width: 1280, Height: 800, DPI: 240, Message: "rotation"}))
	if err != nil || ev.Width != 1280 || ev.Message != "rotation" {
		t.Fatalf("%+v %v", ev, err)
	}
}

func TestRejectBadMagic(t *testing.T) {
	_, err := ReadFrame(bytes.NewReader(make([]byte, HeaderSize)))
	if err == nil {
		t.Fatal("expected bad magic")
	}
}
