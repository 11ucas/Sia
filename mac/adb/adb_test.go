package adb

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindMissing(t *testing.T) {
	candidateOverride = []string{filepath.Join(t.TempDir(), "adb")}
	t.Cleanup(func() { candidateOverride = nil })
	_, err := Find()
	if err == nil {
		t.Fatal("expected missing bundled adb")
	}
	miss, ok := err.(MissingError)
	if !ok {
		t.Fatalf("want MissingError, got %T %v", err, err)
	}
	if !strings.Contains(miss.Error(), "应用包不完整") {
		t.Fatalf("message %q", miss.Error())
	}
}

func TestFindIgnoresPathAndSDKEnv(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "platform-tools")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	fake := filepath.Join(bin, "adb")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("ANDROID_HOME", dir)
	t.Setenv("ANDROID_SDK_ROOT", dir)
	candidateOverride = []string{filepath.Join(t.TempDir(), "missing-adb")}
	t.Cleanup(func() { candidateOverride = nil })
	if _, err := Find(); err == nil {
		t.Fatal("Find used PATH or ANDROID_HOME instead of the bundled binary")
	}
}

func TestFindBundledADB(t *testing.T) {
	got, err := Find()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(got) != "adb" {
		t.Fatalf("got %s", got)
	}
	out, err := exec.Command(got, "version").CombinedOutput()
	if err != nil {
		t.Fatalf("adb version: %v (%s)", err, out)
	}
	if !strings.Contains(string(out), "Android Debug Bridge") {
		t.Fatalf("version output %s", out)
	}
}

func TestRedactPairingCode(t *testing.T) {
	got := redact("Failed: wrong password 123456 extra")
	if got != "Failed: wrong password ****** extra" {
		t.Fatalf("%q", got)
	}
}
