package adb

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// MissingError is returned when the bundled adb binary is not in the app package.
type MissingError struct{}

func (MissingError) Error() string {
	return "这个应用包不完整，缺少内置的 adb。"
}

// candidateOverride, when non-nil, replaces the default search list. Tests use it.
var candidateOverride []string

// Find locates the adb binary shipped with the app. It does not look at PATH,
// ANDROID_HOME, or ANDROID_SDK_ROOT.
func Find() (string, error) {
	for _, c := range bundledCandidates() {
		if usable(c) {
			if abs, err := filepath.Abs(c); err == nil {
				return abs, nil
			}
			return c, nil
		}
	}
	return "", MissingError{}
}

func bundledCandidates() []string {
	if candidateOverride != nil {
		return append([]string(nil), candidateOverride...)
	}
	var out []string
	add := func(parts ...string) {
		out = append(out, filepath.Join(parts...))
	}
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		dir := filepath.Dir(exe)
		add(dir, "adb")
		add(dir, "..", "Resources", "adb")
		add(dir, "resources", "adb")
		add(dir, "resources", "darwin", "adb")
	}
	if wd, err := os.Getwd(); err == nil {
		for d := wd; ; d = filepath.Dir(d) {
			add(d, "resources", "adb")
			add(d, "resources", "darwin", "adb")
			add(d, "resources", "darwin-arm64", "adb")
			add(d, "resources", "darwin-amd64", "adb")
			add(d, "mac", "resources", "adb")
			add(d, "mac", "resources", "darwin", "adb")
			parent := filepath.Dir(d)
			if parent == d {
				break
			}
		}
	}
	return out
}

func usable(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir() && st.Mode()&0o111 != 0
}

// Client runs the bundled adb.
type Client struct {
	Bin string
}

func New() (*Client, error) {
	bin, err := Find()
	if err != nil {
		return nil, err
	}
	return &Client{Bin: bin}, nil
}

func (c *Client) run(ctx context.Context, args ...string) (string, error) {
	if c == nil || c.Bin == "" {
		return "", MissingError{}
	}
	cmd := exec.CommandContext(ctx, c.Bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	out := strings.TrimSpace(stdout.String() + "\n" + stderr.String())
	if err != nil {
		return out, fmt.Errorf("adb %s: %v (%s)", strings.Join(args, " "), err, redact(out))
	}
	return out, nil
}

// Pair runs `adb pair host:port code`. The pairing code is not included in
// returned errors.
func (c *Client) Pair(ctx context.Context, hostport, code string) error {
	if c == nil || c.Bin == "" {
		return MissingError{}
	}
	cmd := exec.CommandContext(ctx, c.Bin, "pair", hostport, code)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	out := strings.TrimSpace(stdout.String() + "\n" + stderr.String())
	if err != nil {
		return fmt.Errorf("adb pair %s: %v (%s)", hostport, err, redact(out))
	}
	low := strings.ToLower(out)
	if strings.Contains(low, "failed") || strings.Contains(low, "error") {
		return fmt.Errorf("adb pair %s: %s", hostport, redact(out))
	}
	return nil
}

// Connect runs `adb connect host:port`.
func (c *Client) Connect(ctx context.Context, hostport string) error {
	out, err := c.run(ctx, "connect", hostport)
	if err != nil {
		return err
	}
	low := strings.ToLower(out)
	if strings.Contains(low, "failed") || strings.Contains(low, "unable") {
		return fmt.Errorf("adb connect %s: %s", hostport, out)
	}
	return nil
}

func (c *Client) Shell(ctx context.Context, serial string, args ...string) (string, error) {
	all := []string{}
	if serial != "" {
		all = append(all, "-s", serial)
	}
	all = append(all, "shell")
	all = append(all, args...)
	return c.run(ctx, all...)
}

func (c *Client) Push(ctx context.Context, serial, local, remote string) error {
	args := []string{}
	if serial != "" {
		args = append(args, "-s", serial)
	}
	args = append(args, "push", local, remote)
	_, err := c.run(ctx, args...)
	return err
}

func (c *Client) Pull(ctx context.Context, serial, remote, local string) error {
	args := []string{}
	if serial != "" {
		args = append(args, "-s", serial)
	}
	args = append(args, "pull", remote, local)
	_, err := c.run(ctx, args...)
	return err
}

func (c *Client) Devices(ctx context.Context) (string, error) {
	return c.run(ctx, "devices")
}

// WaitDevice waits until serial appears as device.
func (c *Client) WaitDevice(ctx context.Context, serial string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		out, err := c.Devices(ctx)
		if err == nil && strings.Contains(out, serial) && strings.Contains(out, "device") {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
	return fmt.Errorf("timed out waiting for %s", serial)
}

func redact(s string) string {
	// Never echo a 6-digit pairing code if adb included it.
	fields := strings.Fields(s)
	for i, f := range fields {
		if len(f) == 6 && isDigits(f) {
			fields[i] = "******"
		}
	}
	return strings.Join(fields, " ")
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}
