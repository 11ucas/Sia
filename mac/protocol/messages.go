package protocol

import (
	"encoding/binary"
	"fmt"
	"unicode/utf8"
)

const (
	CapHEVC      uint32 = 0x1
	CapOpus      uint32 = 0x2
	CapAAC       uint32 = 0x4
	CapClipboard uint32 = 0x8
	CapMulti     uint32 = 0x10
)

// App is one launchable package from APP_LIST.
type App struct {
	Package string
	Label   string
	System  bool
	IconPNG []byte
}

// Hello is the client's first session message.
type Hello struct {
	ProtocolMin uint16
	ProtocolMax uint16
	Token       [32]byte
	ClientName  string
	Caps        uint32
}

func EncodeHello(h Hello) []byte {
	name := []byte(h.ClientName)
	buf := make([]byte, 2+2+32+2+len(name)+4)
	binary.BigEndian.PutUint16(buf[0:2], h.ProtocolMin)
	binary.BigEndian.PutUint16(buf[2:4], h.ProtocolMax)
	copy(buf[4:36], h.Token[:])
	binary.BigEndian.PutUint16(buf[36:38], uint16(len(name)))
	copy(buf[38:], name)
	binary.BigEndian.PutUint32(buf[38+len(name):], h.Caps)
	return buf
}

func DecodeHello(p []byte) (Hello, error) {
	if len(p) < 2+2+32+2+4 {
		return Hello{}, fmt.Errorf("HELLO too short")
	}
	var h Hello
	h.ProtocolMin = binary.BigEndian.Uint16(p[0:2])
	h.ProtocolMax = binary.BigEndian.Uint16(p[2:4])
	copy(h.Token[:], p[4:36])
	n := int(binary.BigEndian.Uint16(p[36:38]))
	if 38+n+4 > len(p) {
		return Hello{}, fmt.Errorf("HELLO name truncated")
	}
	h.ClientName = string(p[38 : 38+n])
	h.Caps = binary.BigEndian.Uint32(p[38+n:])
	return h, nil
}

// HelloAck is the helper's handshake reply. Session restore entries are kept
// as raw count; the first client only needs a successful ACK.
type HelloAck struct {
	Protocol     uint16
	HelperVer    string
	AndroidSDK   uint32
	Caps         uint32
	SessionCount uint16
}

func EncodeHelloAck(a HelloAck) []byte {
	ver := []byte(a.HelperVer)
	buf := make([]byte, 2+2+len(ver)+4+4+2)
	binary.BigEndian.PutUint16(buf[0:2], a.Protocol)
	binary.BigEndian.PutUint16(buf[2:4], uint16(len(ver)))
	copy(buf[4:], ver)
	off := 4 + len(ver)
	binary.BigEndian.PutUint32(buf[off:off+4], a.AndroidSDK)
	binary.BigEndian.PutUint32(buf[off+4:off+8], a.Caps)
	binary.BigEndian.PutUint16(buf[off+8:off+10], a.SessionCount)
	return buf
}

func DecodeHelloAck(p []byte) (HelloAck, error) {
	if len(p) < 2+2+4+4+2 {
		return HelloAck{}, fmt.Errorf("HELLO_ACK too short")
	}
	var a HelloAck
	a.Protocol = binary.BigEndian.Uint16(p[0:2])
	n := int(binary.BigEndian.Uint16(p[2:4]))
	if 4+n+10 > len(p) {
		return HelloAck{}, fmt.Errorf("HELLO_ACK truncated")
	}
	a.HelperVer = string(p[4 : 4+n])
	off := 4 + n
	a.AndroidSDK = binary.BigEndian.Uint32(p[off : off+4])
	a.Caps = binary.BigEndian.Uint32(p[off+4 : off+8])
	a.SessionCount = binary.BigEndian.Uint16(p[off+8 : off+10])
	return a, nil
}

// EncodeAppList writes APP_LIST. helper-protocol.md names the fields but
// does not freeze the layout; this client uses:
//
//	u16 count
//	repeat: u16 pkg_len, pkg, u16 label_len, label, u8 system
func EncodeAppList(apps []App) []byte {
	n := 2
	for _, a := range apps {
		n += 2 + len(a.Package) + 2 + len(a.Label) + 1
	}
	buf := make([]byte, n)
	binary.BigEndian.PutUint16(buf[0:2], uint16(len(apps)))
	off := 2
	for _, a := range apps {
		pkg, label := []byte(a.Package), []byte(a.Label)
		binary.BigEndian.PutUint16(buf[off:off+2], uint16(len(pkg)))
		off += 2
		copy(buf[off:], pkg)
		off += len(pkg)
		binary.BigEndian.PutUint16(buf[off:off+2], uint16(len(label)))
		off += 2
		copy(buf[off:], label)
		off += len(label)
		if a.System {
			buf[off] = 1
		}
		off++
	}
	return buf
}

func DecodeAppList(p []byte) ([]App, error) {
	if len(p) < 2 {
		return nil, fmt.Errorf("APP_LIST too short")
	}
	count := int(binary.BigEndian.Uint16(p[0:2]))
	off := 2
	apps := make([]App, 0, count)
	for i := 0; i < count; i++ {
		pkg, next, err := readLenString(p, off)
		if err != nil {
			return nil, err
		}
		label, next2, err := readLenString(p, next)
		if err != nil {
			return nil, err
		}
		if next2 >= len(p) {
			return nil, fmt.Errorf("APP_LIST missing system flag")
		}
		apps = append(apps, App{Package: pkg, Label: label, System: p[next2] != 0})
		off = next2 + 1
	}
	return apps, nil
}

// OpenSession is the OPEN_SESSION payload from helper-protocol.md.
type OpenSession struct {
	Width, Height, DPI uint16
	CodecPref          byte
	Bitrate            uint32
	MaxFPS             byte
	Flags              byte
	IMEPolicy          byte
	Package            string
}

func DefaultOpenSession(pkg string) OpenSession {
	return OpenSession{
		Width: 1280, Height: 800, DPI: 240,
		CodecPref: 1, Bitrate: 8_000_000, MaxFPS: 60,
		Flags: 1, IMEPolicy: 255, Package: pkg,
	}
}

func EncodeOpenSession(o OpenSession) []byte {
	pkg := []byte(o.Package)
	buf := make([]byte, 2+2+2+1+4+1+1+1+2+len(pkg))
	binary.BigEndian.PutUint16(buf[0:2], o.Width)
	binary.BigEndian.PutUint16(buf[2:4], o.Height)
	binary.BigEndian.PutUint16(buf[4:6], o.DPI)
	buf[6] = o.CodecPref
	binary.BigEndian.PutUint32(buf[7:11], o.Bitrate)
	buf[11] = o.MaxFPS
	buf[12] = o.Flags
	buf[13] = o.IMEPolicy
	binary.BigEndian.PutUint16(buf[14:16], uint16(len(pkg)))
	copy(buf[16:], pkg)
	return buf
}

func DecodeOpenSession(p []byte) (OpenSession, error) {
	if len(p) < 16 {
		return OpenSession{}, fmt.Errorf("OPEN_SESSION too short")
	}
	pkg, _, err := readLenString(p, 14)
	if err != nil {
		return OpenSession{}, err
	}
	return OpenSession{
		Width:     binary.BigEndian.Uint16(p[0:2]),
		Height:    binary.BigEndian.Uint16(p[2:4]),
		DPI:       binary.BigEndian.Uint16(p[4:6]),
		CodecPref: p[6],
		Bitrate:   binary.BigEndian.Uint32(p[7:11]),
		MaxFPS:    p[11],
		Flags:     p[12],
		IMEPolicy: p[13],
		Package:   pkg,
	}, nil
}

// VideoConfig is VIDEO_CONFIG.
type VideoConfig struct {
	Codec   byte
	Width   uint16
	Height  uint16
	DPI     uint16
	Rotation byte
	Bitrate uint32
	Config  []byte
}

func DecodeVideoConfig(p []byte) (VideoConfig, error) {
	if len(p) < 14 {
		return VideoConfig{}, fmt.Errorf("VIDEO_CONFIG too short")
	}
	n := int(binary.BigEndian.Uint16(p[12:14]))
	if 14+n > len(p) {
		return VideoConfig{}, fmt.Errorf("VIDEO_CONFIG truncated")
	}
	return VideoConfig{
		Codec:    p[0],
		Width:    binary.BigEndian.Uint16(p[1:3]),
		Height:   binary.BigEndian.Uint16(p[3:5]),
		DPI:      binary.BigEndian.Uint16(p[5:7]),
		Rotation: p[7],
		Bitrate:  binary.BigEndian.Uint32(p[8:12]),
		Config:   append([]byte(nil), p[14:14+n]...),
	}, nil
}

func EncodeVideoConfig(c VideoConfig) []byte {
	buf := make([]byte, 14+len(c.Config))
	buf[0] = c.Codec
	binary.BigEndian.PutUint16(buf[1:3], c.Width)
	binary.BigEndian.PutUint16(buf[3:5], c.Height)
	binary.BigEndian.PutUint16(buf[5:7], c.DPI)
	buf[7] = c.Rotation
	binary.BigEndian.PutUint32(buf[8:12], c.Bitrate)
	binary.BigEndian.PutUint16(buf[12:14], uint16(len(c.Config)))
	copy(buf[14:], c.Config)
	return buf
}

// VideoFrame is VIDEO_FRAME: pts_us plus Annex-B bytes.
type VideoFrame struct {
	PTSus uint64
	NAL   []byte
}

func DecodeVideoFrame(p []byte) (VideoFrame, error) {
	if len(p) < 8 {
		return VideoFrame{}, fmt.Errorf("VIDEO_FRAME too short")
	}
	return VideoFrame{
		PTSus: binary.BigEndian.Uint64(p[0:8]),
		NAL:   append([]byte(nil), p[8:]...),
	}, nil
}

func EncodeVideoFrame(f VideoFrame) []byte {
	buf := make([]byte, 8+len(f.NAL))
	binary.BigEndian.PutUint64(buf[0:8], f.PTSus)
	copy(buf[8:], f.NAL)
	return buf
}

const MaxSessions = 4

// SessionOpened is SESSION_OPENED. Session id is in the frame header.
type SessionOpened struct {
	DisplayID     uint32
	Width, Height uint16
	DPI           uint16
}

func DecodeSessionOpened(p []byte) (SessionOpened, error) {
	if len(p) < 10 {
		return SessionOpened{}, fmt.Errorf("SESSION_OPENED too short")
	}
	return SessionOpened{
		DisplayID: binary.BigEndian.Uint32(p[0:4]),
		Width:     binary.BigEndian.Uint16(p[4:6]),
		Height:    binary.BigEndian.Uint16(p[6:8]),
		DPI:       binary.BigEndian.Uint16(p[8:10]),
	}, nil
}

func EncodeSessionOpened(s SessionOpened) []byte {
	buf := make([]byte, 10)
	binary.BigEndian.PutUint32(buf[0:4], s.DisplayID)
	binary.BigEndian.PutUint16(buf[4:6], s.Width)
	binary.BigEndian.PutUint16(buf[6:8], s.Height)
	binary.BigEndian.PutUint16(buf[8:10], s.DPI)
	return buf
}

// SessionClosed is SESSION_CLOSED.
type SessionClosed struct {
	Reason  byte
	Message string
}

func DecodeSessionClosed(p []byte) (SessionClosed, error) {
	if len(p) < 3 {
		return SessionClosed{}, fmt.Errorf("SESSION_CLOSED too short")
	}
	msg, _, err := readLenString(p, 1)
	if err != nil {
		return SessionClosed{}, err
	}
	return SessionClosed{Reason: p[0], Message: msg}, nil
}

// DisplayEvent is DISPLAY_EVENT.
type DisplayEvent struct {
	Reason        byte
	Rotation      byte
	Width, Height uint16
	DPI           uint16
	Message       string
}

func DecodeDisplayEvent(p []byte) (DisplayEvent, error) {
	if len(p) < 10 {
		return DisplayEvent{}, fmt.Errorf("DISPLAY_EVENT too short")
	}
	msg, _, err := readLenString(p, 8)
	if err != nil {
		return DisplayEvent{}, err
	}
	return DisplayEvent{
		Reason:   p[0],
		Rotation: p[1],
		Width:    binary.BigEndian.Uint16(p[2:4]),
		Height:   binary.BigEndian.Uint16(p[4:6]),
		DPI:      binary.BigEndian.Uint16(p[6:8]),
		Message:  msg,
	}, nil
}

func EncodeDisplayEvent(e DisplayEvent) []byte {
	msg := []byte(e.Message)
	buf := make([]byte, 10+len(msg))
	buf[0] = e.Reason
	buf[1] = e.Rotation
	binary.BigEndian.PutUint16(buf[2:4], e.Width)
	binary.BigEndian.PutUint16(buf[4:6], e.Height)
	binary.BigEndian.PutUint16(buf[6:8], e.DPI)
	binary.BigEndian.PutUint16(buf[8:10], uint16(len(msg)))
	copy(buf[10:], msg)
	return buf
}

const DisplayRotation = 1

// EncodeGetAppIcon writes GET_APP_ICON: u16 pkg_len, pkg.
func EncodeGetAppIcon(pkg string) []byte {
	b := []byte(pkg)
	buf := make([]byte, 2+len(b))
	binary.BigEndian.PutUint16(buf[0:2], uint16(len(b)))
	copy(buf[2:], b)
	return buf
}

func DecodeGetAppIcon(p []byte) (string, error) {
	pkg, _, err := readLenString(p, 0)
	return pkg, err
}

// AppIcon is APP_ICON: u16 pkg_len, pkg, u32 png_len, png.
type AppIcon struct {
	Package string
	PNG     []byte
}

func EncodeAppIcon(icon AppIcon) []byte {
	pkg := []byte(icon.Package)
	buf := make([]byte, 2+len(pkg)+4+len(icon.PNG))
	binary.BigEndian.PutUint16(buf[0:2], uint16(len(pkg)))
	copy(buf[2:], pkg)
	off := 2 + len(pkg)
	binary.BigEndian.PutUint32(buf[off:off+4], uint32(len(icon.PNG)))
	copy(buf[off+4:], icon.PNG)
	return buf
}

func DecodeAppIcon(p []byte) (AppIcon, error) {
	pkg, off, err := readLenString(p, 0)
	if err != nil {
		return AppIcon{}, err
	}
	if off+4 > len(p) {
		return AppIcon{}, fmt.Errorf("APP_ICON truncated")
	}
	n := int(binary.BigEndian.Uint32(p[off : off+4]))
	off += 4
	if n < 0 || off+n > len(p) {
		return AppIcon{}, fmt.Errorf("APP_ICON png truncated")
	}
	return AppIcon{Package: pkg, PNG: append([]byte(nil), p[off:off+n]...)}, nil
}

func readLenString(p []byte, off int) (string, int, error) {
	if off+2 > len(p) {
		return "", 0, fmt.Errorf("truncated length")
	}
	n := int(binary.BigEndian.Uint16(p[off : off+2]))
	off += 2
	if off+n > len(p) {
		return "", 0, fmt.Errorf("truncated string")
	}
	s := string(p[off : off+n])
	if !utf8.ValidString(s) {
		return "", 0, fmt.Errorf("invalid utf-8")
	}
	return s, off + n, nil
}
