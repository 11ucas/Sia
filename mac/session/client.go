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

	rpcMu   sync.Mutex
	waitMu  sync.Mutex
	waiter  *waiter
	handler func(protocol.Frame)
	closed  chan struct{}
	once    sync.Once
}

type waiter struct {
	want byte
	ch   chan rpcResult
}

type rpcResult struct {
	frame protocol.Frame
	err   error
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
	return &Client{conn: c, closed: make(chan struct{})}, nil
}

func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	c.once.Do(func() { close(c.closed) })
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

// Handshake sends HELLO and waits for HELLO_ACK. Call Start afterwards.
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

// Start begins the read loop. Control replies complete ListApps / GetAppIcon;
// every other frame goes to handler.
func (c *Client) Start(handler func(protocol.Frame)) {
	c.handler = handler
	go c.readLoop()
}

func (c *Client) readLoop() {
	for {
		f, err := c.recv()
		if err != nil {
			c.failWaiter(err)
			if c.handler != nil {
				c.handler(protocol.Frame{Type: protocol.TypeGOODBYE})
			}
			return
		}
		if c.deliverWaiter(f) {
			continue
		}
		if c.handler != nil {
			c.handler(f)
		}
	}
}

func (c *Client) deliverWaiter(f protocol.Frame) bool {
	c.waitMu.Lock()
	w := c.waiter
	c.waitMu.Unlock()
	if w == nil {
		return false
	}
	if f.Type != w.want && f.Type != protocol.TypeERROR {
		return false
	}
	c.waitMu.Lock()
	if c.waiter == w {
		c.waiter = nil
	}
	c.waitMu.Unlock()
	w.ch <- rpcResult{frame: f}
	return true
}

func (c *Client) failWaiter(err error) {
	c.waitMu.Lock()
	w := c.waiter
	c.waiter = nil
	c.waitMu.Unlock()
	if w != nil {
		w.ch <- rpcResult{err: err}
	}
}

func (c *Client) call(typ byte, payload []byte, want byte) (protocol.Frame, error) {
	c.rpcMu.Lock()
	defer c.rpcMu.Unlock()
	ch := make(chan rpcResult, 1)
	c.waitMu.Lock()
	c.waiter = &waiter{want: want, ch: ch}
	c.waitMu.Unlock()
	if err := c.send(typ, 0, payload); err != nil {
		c.waitMu.Lock()
		c.waiter = nil
		c.waitMu.Unlock()
		return protocol.Frame{}, err
	}
	select {
	case r := <-ch:
		if r.err != nil {
			return protocol.Frame{}, r.err
		}
		if r.frame.Type == protocol.TypeERROR {
			return protocol.Frame{}, fmt.Errorf("helper rejected request")
		}
		return r.frame, nil
	case <-time.After(10 * time.Second):
		c.waitMu.Lock()
		c.waiter = nil
		c.waitMu.Unlock()
		return protocol.Frame{}, fmt.Errorf("helper request timed out")
	case <-c.closed:
		return protocol.Frame{}, fmt.Errorf("session closed")
	}
}

// ListApps sends LIST_APPS and waits for APP_LIST.
func (c *Client) ListApps() ([]protocol.App, error) {
	f, err := c.call(protocol.TypeLISTAPPS, nil, protocol.TypeAPPLIST)
	if err != nil {
		return nil, err
	}
	return protocol.DecodeAppList(f.Payload)
}

// GetAppIcon asks for one launcher PNG.
func (c *Client) GetAppIcon(pkg string) ([]byte, error) {
	f, err := c.call(protocol.TypeGETAPPICON, protocol.EncodeGetAppIcon(pkg), protocol.TypeAPPICON)
	if err != nil {
		return nil, err
	}
	icon, err := protocol.DecodeAppIcon(f.Payload)
	if err != nil {
		return nil, err
	}
	return icon.PNG, nil
}

// OpenSession sends OPEN_SESSION. SESSION_OPENED arrives on the read loop.
func (c *Client) OpenSession(pkg string) error {
	return c.send(protocol.TypeOPENSESSION, 0, protocol.EncodeOpenSession(protocol.DefaultOpenSession(pkg)))
}

// CloseSession asks the helper to tear down one virtual display.
func (c *Client) CloseSession(id uint32) error {
	return c.send(protocol.TypeCLOSESESSION, id, nil)
}

// ReadFrame reads the next session frame. Prefer Start after Handshake.
func (c *Client) ReadFrame() (protocol.Frame, error) {
	return c.recv()
}
