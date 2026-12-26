//go:build darwin

package vt

import (
	"os"
	"testing"
)

func TestDecodeH264Hardware(t *testing.T) {
	decodeSample(t, H264, "../assets/sample.h264")
}

func TestDecodeHEVCHardware(t *testing.T) {
	decodeSample(t, HEVC, "../assets/sample.h265")
}

func decodeSample(t *testing.T, codec Codec, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	stream, err := ParseAnnexB(data, codec)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := NewDecoder(codec, stream)
	if err != nil {
		t.Fatal(err)
	}
	defer dec.Close()
	n := 8
	if n > len(stream.Units) {
		n = len(stream.Units)
	}
	var last *Frame
	for i := 0; i < n; i++ {
		f, err := dec.Decode(stream.Units[i])
		if err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		if last != nil {
			last.Release()
		}
		last = f
		if f.Width != 640 || f.Height != 360 {
			t.Fatalf("frame %d size %dx%d", i, f.Width, f.Height)
		}
		if PixelFormat(f.PixelBuffer) != pixelFormat420v {
			t.Fatalf("frame %d pixel format %#x, want NV12 420v", i, PixelFormat(f.PixelBuffer))
		}
		if IOSurface(f.PixelBuffer) == 0 {
			t.Fatalf("frame %d has no IOSurface", i)
		}
	}
	if last != nil {
		last.Release()
	}
	if !dec.Hardware() {
		t.Log("decoder did not report hardware acceleration")
	} else {
		t.Logf("%s hardware decode ok, %d frames", codec, n)
	}
}
