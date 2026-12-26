package pair

import (
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	Prefix     = "SIA1:PAIR"
	SystemADB  = "WIFI:T:ADB"
	SessionLen = 10
	TTL        = 120 * time.Second
)

// Guide is the one-time pairing material shown as a QR code.
type Guide struct {
	MacName   string
	SessionID string
	Expiry    time.Time
}

// Payload is the QR text: SIA1:PAIR;N:<mac-name>;I:<session-id>;E:<unix-expiry>;;
func (g Guide) Payload() string {
	return fmt.Sprintf("%s;N:%s;I:%s;E:%d;;", Prefix, g.MacName, g.SessionID, g.Expiry.Unix())
}

// NewGuide builds fresh pairing material. name is sanitized for the QR.
func NewGuide(name string, now time.Time) (Guide, error) {
	id, err := randomSessionID()
	if err != nil {
		return Guide{}, err
	}
	return Guide{
		MacName:   SanitizeName(name),
		SessionID: id,
		Expiry:    now.Add(TTL),
	}, nil
}

// Expired reports whether the guide is past its expiry.
func (g Guide) Expired(now time.Time) bool {
	return !now.Before(g.Expiry)
}

// Parse reads a Sia pairing guide. WIFI:T:ADB payloads are rejected.
func Parse(text string, now time.Time) (Guide, error) {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, SystemADB) {
		return Guide{}, fmt.Errorf("system wireless-debugging QR, not a Sia guide")
	}
	if !strings.HasPrefix(text, Prefix+";") {
		return Guide{}, fmt.Errorf("not a Sia pairing guide")
	}
	body := strings.TrimSuffix(strings.TrimPrefix(text, Prefix+";"), ";;")
	fields := map[string]string{}
	for _, part := range strings.Split(body, ";") {
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, ":")
		if !ok {
			return Guide{}, fmt.Errorf("bad field %q", part)
		}
		fields[k] = v
	}
	name, id, exp := fields["N"], fields["I"], fields["E"]
	if name == "" || id == "" || exp == "" {
		return Guide{}, fmt.Errorf("missing N, I, or E")
	}
	if strings.ContainsAny(name, ";: \t\n") {
		return Guide{}, fmt.Errorf("mac name contains reserved characters")
	}
	unix, err := strconv.ParseInt(exp, 10, 64)
	if err != nil {
		return Guide{}, fmt.Errorf("bad expiry")
	}
	g := Guide{MacName: name, SessionID: id, Expiry: time.Unix(unix, 0)}
	if g.Expired(now) {
		return Guide{}, fmt.Errorf("pairing guide expired")
	}
	return g, nil
}

// SanitizeName strips characters the QR format reserves.
func SanitizeName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimSuffix(name, ".local")
	var b strings.Builder
	for _, r := range name {
		switch {
		case r == ';' || r == ':' || unicode.IsSpace(r):
			b.WriteByte('-')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "Mac"
	}
	return out
}

func randomSessionID() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	buf := make([]byte, SessionLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	for i := range buf {
		buf[i] = alphabet[int(buf[i])%len(alphabet)]
	}
	return string(buf), nil
}

// ValidPairingCode reports whether s is a 6-digit wireless debugging code.
func ValidPairingCode(s string) bool {
	if len(s) != 6 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
