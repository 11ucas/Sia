package adb

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("ANDROID_HOME", "")
	t.Setenv("ANDROID_SDK_ROOT", "")
	_, err := Find()
	if err == nil {
		t.Skip("this machine has adb on a well-known path")
	}
	if _, ok := err.(MissingError); !ok {
		t.Fatalf("want MissingError, got %T %v", err, err)
	}
}

func TestFindFromAndroidHome(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "platform-tools")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	adb := filepath.Join(bin, "adb")
	if err := os.WriteFile(adb, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	t.Setenv("ANDROID_HOME", dir)
	t.Setenv("ANDROID_SDK_ROOT", "")
	got, err := Find()
	if err != nil {
		t.Fatal(err)
	}
	if got != adb {
		t.Fatalf("got %s want %s", got, adb)
	}
}

func TestRedactPairingCode(t *testing.T) {
	got := redact("Failed: wrong password 123456 extra")
	if got != "Failed: wrong password ****** extra" {
		t.Fatalf("%q", got)
	}
}
