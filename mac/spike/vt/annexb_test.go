package vt

import (
	"os"
	"testing"
)

func TestParseH264(t *testing.T) {
	data, err := os.ReadFile("../assets/sample.h264")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseAnnexB(data, H264)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.SPS) == 0 || len(s.PPS) == 0 {
		t.Fatalf("missing parameter sets sps=%d pps=%d", len(s.SPS), len(s.PPS))
	}
	if len(s.Units) < 100 {
		t.Fatalf("units %d, want about 120", len(s.Units))
	}
	if !s.Units[0].Key {
		t.Fatal("first unit should be a keyframe")
	}
}

func TestParseHEVC(t *testing.T) {
	data, err := os.ReadFile("../assets/sample.h265")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseAnnexB(data, HEVC)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.VPS) == 0 || len(s.SPS) == 0 || len(s.PPS) == 0 {
		t.Fatalf("missing parameter sets vps=%d sps=%d pps=%d", len(s.VPS), len(s.SPS), len(s.PPS))
	}
	if len(s.Units) < 100 {
		t.Fatalf("units %d, want about 120", len(s.Units))
	}
}
