package helper

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"siamac/adb"
)

const (
	RemoteJar   = "/data/local/tmp/sia-helper.jar"
	RemoteToken = "/data/local/tmp/sia-helper.token"
	RemoteReady = "/data/local/tmp/sia-helper.ready"
	MainClass   = "app.sia.helper.Main"
)

// Ready is the helper ready-file JSON.
type Ready struct {
	Protocol      int    `json:"protocol"`
	HelperVersion string `json:"helper_version"`
	PID           int    `json:"pid"`
	Port          int    `json:"port"`
	CertSHA256    string `json:"cert_sha256"`
	AndroidSDK    int    `json:"android_sdk"`
	Manufacturer  string `json:"manufacturer"`
	Model         string `json:"model"`
}

// MissingJarError means this Mac build does not yet ship sia-helper.jar.
type MissingJarError struct{}

func (MissingJarError) Error() string {
	return "这台 Mac 尚未包含 sia-helper.jar。helper 由后续设备端实现提供；现在可以完成配对和 ADB 连接，但还不能建立会话或读取应用列表。"
}

// FindJar looks for a bundled helper jar next to the app or in the repo.
func FindJar() (string, error) {
	candidates := []string{
		"resources/sia-helper.jar",
		"sia-helper.jar",
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "sia-helper.jar"),
			filepath.Join(dir, "..", "Resources", "sia-helper.jar"),
		)
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c, nil
		}
	}
	return "", MissingJarError{}
}

// Start pushes and launches the helper, then reads the ready file.
func Start(ctx context.Context, client *adb.Client, serial, jarPath string) (Ready, [32]byte, error) {
	var token [32]byte
	if client == nil {
		return Ready{}, token, adb.MissingError{}
	}
	if jarPath == "" {
		var err error
		jarPath, err = FindJar()
		if err != nil {
			return Ready{}, token, err
		}
	}
	if _, err := rand.Read(token[:]); err != nil {
		return Ready{}, token, err
	}
	if err := client.Push(ctx, serial, jarPath, RemoteJar); err != nil {
		return Ready{}, token, err
	}
	tmp, err := os.CreateTemp("", "sia-helper-token-*")
	if err != nil {
		return Ready{}, token, err
	}
	tokenPath := tmp.Name()
	defer os.Remove(tokenPath)
	if _, err := tmp.Write(token[:]); err != nil {
		tmp.Close()
		return Ready{}, token, err
	}
	tmp.Close()
	if err := client.Push(ctx, serial, tokenPath, RemoteToken); err != nil {
		return Ready{}, token, err
	}
	_, _ = client.Shell(ctx, serial, "rm", "-f", RemoteReady)
	launch := fmt.Sprintf("CLASSPATH=%s app_process /system/bin %s --jar=%s --token-file=%s --ready-file=%s --bind=0.0.0.0 --port=0",
		RemoteJar, MainClass, RemoteJar, RemoteToken, RemoteReady)
	go func() {
		_, _ = client.Shell(context.Background(), serial, "sh", "-c", launch)
	}()

	deadline := time.Now().Add(15 * time.Second)
	localReady := filepath.Join(os.TempDir(), "sia-helper.ready")
	for time.Now().Before(deadline) {
		if err := client.Pull(ctx, serial, RemoteReady, localReady); err == nil {
			data, err := os.ReadFile(localReady)
			if err == nil {
				var ready Ready
				if json.Unmarshal(data, &ready) == nil && ready.Port > 0 {
					return ready, token, nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return Ready{}, token, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	return Ready{}, token, fmt.Errorf("helper 启动超时")
}

// FileSHA256 hashes a local file.
func FileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
