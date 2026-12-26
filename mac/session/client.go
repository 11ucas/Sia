package session

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"net"
	"sync"
	"time"

	"siamac/protocol"
)

// Client is a TLS session to the on-device helper.
type Client struct {
	conn net.Conn
	mu   sync.Mutex
	seq  uint32
}

// Dial connects to host:port over TLS 1.3 and pins the helper certificate.
func Dial(addr, certSHA256 string, timeout time.Duration) (*Client, error) {
	d := net.Dialer{Timeout: timeout}
	raw, err := d.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	cfg := &tls.Config{
		MinVersion:         tls.VersionTLS13,
		InsecureSkipVerify: true, // pin below
		VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if certSHA256 == "" {
				return fmt.Errorf("missing helper certificate fingerprint")
			}
			if len(rawCerts) == 0 {
				return fmt.Errorf("helper presented no certificate")
			}
			sum := sha256.Sum256(rawCerts[0])
			got := hex.EncodeToString(sum[:])
			if got != certSHA256 {
				return fmt.Errorf("helper certificate fingerprint mismatch")
			}
			return nil
		},
	}
	c := tls.Client(raw, cfg)
	if err := c.Handshake(); err != nil {
		raw.Close()
		return nil, err
	}
	return &Client{conn: c}, nil
}

func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

func (c *Client) nextSeq() uint32 {
	c.seq++
	return c.seq
}

func (c *Client) send(typ byte, session uint32, payload []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return protocol.WriteFrame(c.conn, protocol.Frame{
		Type: typ, SessionID: session, Seq: c.nextSeq(), Payload: payload,
	})
}

func (c *Client) recv() (protocol.Frame, error) {
	return protocol.ReadFrame(c.conn)
}

// Handshake sends HELLO and waits for HELLO_ACK.
func (c *Client) Handshake(token [32]byte) (protocol.HelloAck, error) {
	hello := protocol.Hello{
		ProtocolMin: 1, ProtocolMax: 1, Token: token,
		ClientName: "SiaMac", Caps: protocol.CapHEVC | protocol.CapMulti,
	}
	if err := c.send(protocol.TypeHELLO, 0, protocol.EncodeHello(hello)); err != nil {
		return protocol.HelloAck{}, err
	}
	_ = c.conn.SetDeadline(time.Now().Add(10 * time.Second))
	defer c.conn.SetDeadline(time.Time{})
	for {
		f, err := c.recv()
		if err != nil {
			return protocol.HelloAck{}, err
		}
		if f.Type == protocol.TypeHELLOACK {
			return protocol.DecodeHelloAck(f.Payload)
		}
		if f.Type == protocol.TypeERROR {
			return protocol.HelloAck{}, fmt.Errorf("helper error during HELLO")
		}
	}
}

// ListApps sends LIST_APPS and waits for APP_LIST.
func (c *Client) ListApps() ([]protocol.App, error) {
	if err := c.send(protocol.TypeLISTAPPS, 0, nil); err != nil {
		return nil, err
	}
	_ = c.conn.SetDeadline(time.Now().Add(10 * time.Second))
	defer c.conn.SetDeadline(time.Time{})
	for {
		f, err := c.recv()
		if err != nil {
			return nil, err
		}
		switch f.Type {
		case protocol.TypeAPPLIST:
			return protocol.DecodeAppList(f.Payload)
		case protocol.TypeERROR:
			return nil, fmt.Errorf("helper rejected LIST_APPS")
		}
	}
}

// OpenSession sends OPEN_SESSION. The helper may not be available yet; the
// caller treats a send as the stub succeeding at the protocol layer.
func (c *Client) OpenSession(pkg string) error {
	return c.send(protocol.TypeOPENSESSION, 0, protocol.EncodeOpenSession(protocol.DefaultOpenSession(pkg)))
}

// ReadFrame reads the next session frame, used for video.
func (c *Client) ReadFrame() (protocol.Frame, error) {
	return c.recv()
}
