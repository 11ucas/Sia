package session

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"net"
	"testing"
	"time"

	"siamac/protocol"
)

func TestHandshakeListAndOpen(t *testing.T) {
	cert, der, pin := testCert(t)
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS13,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	done := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		f, err := protocol.ReadFrame(conn)
		if err != nil {
			done <- err
			return
		}
		if f.Type != protocol.TypeHELLO {
			done <- errType(f.Type)
			return
		}
		ack := protocol.EncodeHelloAck(protocol.HelloAck{Protocol: 1, HelperVer: "test", AndroidSDK: 34})
		if err := protocol.WriteFrame(conn, protocol.Frame{Type: protocol.TypeHELLOACK, Seq: 1, Payload: ack}); err != nil {
			done <- err
			return
		}
		f, err = protocol.ReadFrame(conn)
		if err != nil {
			done <- err
			return
		}
		if f.Type != protocol.TypeLISTAPPS {
			done <- errType(f.Type)
			return
		}
		list := protocol.EncodeAppList([]protocol.App{{Package: "com.android.settings", Label: "Settings", System: true}})
		if err := protocol.WriteFrame(conn, protocol.Frame{Type: protocol.TypeAPPLIST, Seq: 2, Payload: list}); err != nil {
			done <- err
			return
		}
		f, err = protocol.ReadFrame(conn)
		if err != nil {
			done <- err
			return
		}
		if f.Type != protocol.TypeOPENSESSION {
			done <- errType(f.Type)
			return
		}
		open, err := protocol.DecodeOpenSession(f.Payload)
		if err != nil {
			done <- err
			return
		}
		if open.Package != "com.android.settings" {
			done <- errType(0)
			return
		}
		done <- nil
	}()

	_ = der
	cli, err := Dial(ln.Addr().String(), pin, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	var tok [32]byte
	if _, err := cli.Handshake(tok); err != nil {
		t.Fatal(err)
	}
	cli.Start(nil)
	apps, err := cli.ListApps()
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 1 || apps[0].Label != "Settings" {
		t.Fatalf("%+v", apps)
	}
	if err := cli.OpenSession("com.android.settings"); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func errType(t byte) error {
	return &typeErr{t}
}

type typeErr struct{ t byte }

func (e *typeErr) Error() string { return "unexpected type" }

func testCert(t *testing.T) (tls.Certificate, []byte, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "sia-helper"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(der)
	return cert, der, hex.EncodeToString(sum[:])
}
