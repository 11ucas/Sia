package discover

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

const (
	PairingService = "_adb-tls-pairing._tcp"
	ConnectService = "_adb-tls-connect._tcp"
	PolicyDenied   = -65570
)

// Service is one resolved Bonjour instance.
type Service struct {
	Name string
	Type string
	Host string
	IPv4 string
	Port int
}

func (s Service) Addr() string {
	ip := s.IPv4
	if ip == "" {
		ip = s.Host
	}
	return net.JoinHostPort(ip, strconv.Itoa(s.Port))
}

// GUID extracts the device GUID from an adb-<guid> instance name.
func GUID(instance string) string {
	instance = strings.TrimSuffix(instance, ".")
	if i := strings.Index(instance, "."); i >= 0 {
		instance = instance[:i]
	}
	instance = strings.TrimPrefix(instance, "adb-")
	if i := strings.Index(instance, "-"); i >= 0 {
		// connect instances are often adb-<serial>-<suffix>
		return instance
	}
	return instance
}

// ParseBrowseLine parses one `dns-sd -B` output line.
// Example: `12:00:00.000  Add        3  14 local.  _adb-tls-pairing._tcp.  adb-XXXX`
func ParseBrowseLine(line, serviceType string) (name string, add bool, ok bool) {
	fields := strings.Fields(line)
	if len(fields) < 7 {
		return "", false, false
	}
	action := fields[1]
	if action != "Add" && action != "Rmv" {
		return "", false, false
	}
	inst := fields[len(fields)-1]
	return inst, action == "Add", true
}

// ParseLookup parses `dns-sd -L` output for host and port.
// Example: `adb-XXXX._adb-tls-pairing._tcp.local. can be reached at Pixel.local.:37123 (interface 14)`
func ParseLookup(output string) (host string, port int, err error) {
	for _, line := range strings.Split(output, "\n") {
		if !strings.Contains(line, "can be reached at") {
			continue
		}
		_, rest, ok := strings.Cut(line, "can be reached at ")
		if !ok {
			continue
		}
		rest = strings.TrimSpace(rest)
		if i := strings.Index(rest, " ("); i >= 0 {
			rest = rest[:i]
		}
		h, p, err := net.SplitHostPort(rest)
		if err != nil {
			// host:port without brackets
			h, p, ok = strings.Cut(rest, ":")
			if !ok {
				return "", 0, fmt.Errorf("bad lookup %q", rest)
			}
		}
		port, err = strconv.Atoi(p)
		if err != nil {
			return "", 0, err
		}
		return strings.TrimSuffix(h, "."), port, nil
	}
	return "", 0, fmt.Errorf("no reachable address in lookup output")
}

// PolicyDeniedOutput reports whether dns-sd failed because local network
// privacy denied the browse.
func PolicyDeniedOutput(s string) bool {
	return strings.Contains(s, "-65570") || strings.Contains(s, "PolicyDenied") || strings.Contains(s, "NoAuth")
}
