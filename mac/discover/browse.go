package discover

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Browser watches pairing and connect services with dns-sd.
type Browser struct {
	mu       sync.Mutex
	pairing  map[string]Service
	connect  map[string]Service
	denied   bool
	lastErr  error
	cancel   context.CancelFunc
}

func NewBrowser() *Browser {
	return &Browser{
		pairing: map[string]Service{},
		connect: map[string]Service{},
	}
}

func (b *Browser) Denied() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.denied
}

func (b *Browser) LastError() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.lastErr
}

func (b *Browser) Pairing() []Service {
	b.mu.Lock()
	defer b.mu.Unlock()
	return values(b.pairing)
}

func (b *Browser) Connect() []Service {
	b.mu.Lock()
	defer b.mu.Unlock()
	return values(b.connect)
}

func values(m map[string]Service) []Service {
	out := make([]Service, 0, len(m))
	for _, s := range m {
		out = append(out, s)
	}
	return out
}

// Start begins browsing both TLS ADB services. It returns immediately.
func (b *Browser) Start(parent context.Context) {
	b.Stop()
	ctx, cancel := context.WithCancel(parent)
	b.mu.Lock()
	b.cancel = cancel
	b.denied = false
	b.lastErr = nil
	b.mu.Unlock()
	go b.loop(ctx, PairingService, true)
	go b.loop(ctx, ConnectService, false)
}

func (b *Browser) Stop() {
	b.mu.Lock()
	cancel := b.cancel
	b.cancel = nil
	b.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (b *Browser) loop(ctx context.Context, service string, pairing bool) {
	for ctx.Err() == nil {
		err := b.browseOnce(ctx, service, pairing)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			b.mu.Lock()
			b.lastErr = err
			if PolicyDeniedOutput(err.Error()) {
				b.denied = true
			}
			b.mu.Unlock()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (b *Browser) browseOnce(ctx context.Context, service string, pairing bool) error {
	cmd := exec.CommandContext(ctx, "dns-sd", "-B", service, "local.")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	buf := make([]byte, 4096)
	deadline := time.Now().Add(8 * time.Second)
	seen := map[string]bool{}
	for time.Now().Before(deadline) && ctx.Err() == nil {
		_ = setReadDeadline(stdout, 500*time.Millisecond)
		n, rerr := stdout.Read(buf)
		chunk := string(buf[:n])
		if PolicyDeniedOutput(chunk) || PolicyDeniedOutput(stderr.String()) {
			return fmt.Errorf("local network denied: %s", strings.TrimSpace(chunk+" "+stderr.String()))
		}
		for _, line := range strings.Split(chunk, "\n") {
			name, add, ok := ParseBrowseLine(line, service)
			if !ok {
				continue
			}
			if !add {
				b.mu.Lock()
				if pairing {
					delete(b.pairing, name)
				} else {
					delete(b.connect, name)
				}
				b.mu.Unlock()
				continue
			}
			if seen[name] {
				continue
			}
			seen[name] = true
			svc, err := resolve(ctx, name, service)
			if err != nil {
				continue
			}
			b.mu.Lock()
			b.denied = false
			if pairing {
				b.pairing[name] = svc
			} else {
				b.connect[name] = svc
			}
			b.mu.Unlock()
		}
		if rerr != nil && n == 0 {
			if ctx.Err() != nil {
				return ctx.Err()
			}
		}
	}
	if PolicyDeniedOutput(stderr.String()) {
		return fmt.Errorf("local network denied: %s", stderr.String())
	}
	return nil
}

func resolve(ctx context.Context, name, service string) (Service, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "dns-sd", "-L", name, service, "local.")
	out, err := cmd.CombinedOutput()
	if err != nil && len(out) == 0 {
		return Service{}, err
	}
	host, port, err := ParseLookup(string(out))
	if err != nil {
		return Service{}, err
	}
	svc := Service{Name: name, Type: service, Host: host, Port: port}
	if ip := firstIPv4(host); ip != "" {
		svc.IPv4 = ip
	}
	return svc, nil
}

func firstIPv4(host string) string {
	if ip := net.ParseIP(host); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			return v4.String()
		}
		return ""
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		return ""
	}
	for _, ip := range ips {
		if v4 := ip.To4(); v4 != nil {
			return v4.String()
		}
	}
	return ""
}

func setReadDeadline(r any, d time.Duration) error {
	type deadliner interface{ SetReadDeadline(time.Time) error }
	if x, ok := r.(deadliner); ok {
		return x.SetReadDeadline(time.Now().Add(d))
	}
	return nil
}

// TriggerLocalNetwork sends a multicast DNS query so macOS can show the
// local-network permission prompt for this GUI app.
func TriggerLocalNetwork() {
	conn, err := net.DialTimeout("udp4", "224.0.0.251:5353", 500*time.Millisecond)
	if err != nil {
		return
	}
	_, _ = conn.Write([]byte{0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	_ = conn.Close()
}
