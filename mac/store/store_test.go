package store

import (
	"path/filepath"
	"testing"
)

func TestSaveLoadOmitsPorts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "paired.json")
	s := &Store{Path: path}
	if s.Paired() {
		t.Fatal("empty store should be unpaired")
	}
	if err := s.Save([]Device{{GUID: "abc", Serial: "xyz", DisplayName: "Pixel"}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].GUID != "abc" || got[0].DisplayName != "Pixel" {
		t.Fatalf("%+v", got)
	}
	if !s.Paired() {
		t.Fatal("expected paired")
	}
}
