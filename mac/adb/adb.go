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

// MissingError is returned when no platform adb binary is found.
type MissingError struct{}

func (MissingError) Error() string {
	return "未找到 adb。请安装 Android SDK platform-tools，并确保 adb 在 PATH 中，或设置 ANDROID_HOME / ANDROID_SDK_ROOT。"
}

// Find locates a platform adb binary.
func Find() (string, error) {
	if p, err := exec.LookPath("adb"); err == nil {
		return p, nil
	}
	var candidates []string
	for _, env := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT"} {
		if root := os.Getenv(env); root != "" {
			candidates = append(candidates, filepath.Join(root, "platform-tools", "adb"))
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates,
			filepath.Join(home, "Library", "Android", "sdk", "platform-tools", "adb"),
			filepath.Join(home, "Android", "Sdk", "platform-tools", "adb"),
		)
	}
	candidates = append(candidates,
		"/opt/homebrew/bin/adb",
		"/usr/local/bin/adb",
	)
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c, nil
		}
	}
	return "", MissingError{}
}

// Client runs platform adb.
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
