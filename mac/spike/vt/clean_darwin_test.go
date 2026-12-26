//go:build darwin

package vt

import (
	"os"
	"testing"
)

func TestDecodedSMPTEBarsAreClean(t *testing.T) {
	check := func(codec Codec, path string) {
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
		f, err := dec.Decode(stream.Units[0])
		if err != nil {
			t.Fatal(err)
		}
		defer f.Release()
		y, _, ys, _, w, h, err := DumpNV12(f.PixelBuffer)
		if err != nil {
			t.Fatal(err)
		}
		if w != 640 || h != 360 {
			t.Fatalf("%s size %dx%d", codec, w, h)
		}
		// SMPTE bars are seven vertical strips. Sample the top band of each
		// strip; neighbouring strips must differ, and a strip must be flat.
		row := 20
		var prev int
		for i := 0; i < 7; i++ {
			x := (i*2 + 1) * w / 14
			v := int(y[row*ys+x])
			if i > 0 && abs(v-prev) < 8 {
				t.Fatalf("%s bars %d and %d too similar: %d vs %d", codec, i-1, i, prev, v)
			}
			flat := int(y[row*ys+x+8])
			if abs(flat-v) > 6 {
				t.Fatalf("%s bar %d is not flat: %d vs %d", codec, i, v, flat)
			}
			prev = v
		}
	}
	check(H264, "../assets/sample.h264")
	check(HEVC, "../assets/sample.h265")
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
