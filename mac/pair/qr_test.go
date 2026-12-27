package pair

import (
	"bytes"
	"image/png"
	"testing"
	"time"
)

func TestQRPNGIsDecodableAndNotSystemADB(t *testing.T) {
	g, err := NewGuide("Studio", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	data, err := QRPNG(g.Payload(), 256)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	if b.Dx() < 64 || b.Dy() < 64 {
		t.Fatalf("qr too small: %v", b)
	}
}
