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
}

func TestRejectBadMagic(t *testing.T) {
	_, err := ReadFrame(bytes.NewReader(make([]byte, HeaderSize)))
	if err == nil {
		t.Fatal("expected bad magic")
	}
}
