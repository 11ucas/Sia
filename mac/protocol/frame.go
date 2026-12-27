package protocol

import (
	"encoding/binary"
	"fmt"
	"io"
)

const (
	Magic0, Magic1, Magic2, Magic3 = 0x53, 0x49, 0x41, 0x31 // SIA1
	Version                        = 1
	HeaderSize                     = 20
	MaxPayload                     = 1_048_576
)

const (
	FlagKeyframe      uint16 = 1 << 0
	FlagConfig        uint16 = 1 << 1
	FlagEnd           uint16 = 1 << 2
	FlagIgnoreUnknown uint16 = 1 << 3
)

const (
	TypeHELLO           byte = 0x01
	TypeHELLOACK        byte = 0x02
	TypePING            byte = 0x03
	TypePONG            byte = 0x04
	TypeERROR           byte = 0x05
	TypeGOODBYE         byte = 0x06
	TypeLISTAPPS        byte = 0x07
	TypeAPPLIST         byte = 0x08
	TypeOPENSESSION     byte = 0x09
	TypeSESSIONOPENED   byte = 0x0A
	TypeCLOSESESSION    byte = 0x0B
	TypeSESSIONCLOSED   byte = 0x0C
	TypeGETAPPICON      byte = 0x11
	TypeAPPICON         byte = 0x12
	TypeVIDEOCONFIG     byte = 0x20
	TypeVIDEOFRAME      byte = 0x21
	TypeDISPLAYEVENT    byte = 0x2E
)

// Frame is one length-prefixed SIA1 message.
type Frame struct {
	Type      byte
	Flags     uint16
	SessionID uint32
	Seq       uint32
	Payload   []byte
}

// WriteFrame writes a frame to w.
func WriteFrame(w io.Writer, f Frame) error {
	if len(f.Payload) > MaxPayload {
		return fmt.Errorf("payload %d exceeds %d", len(f.Payload), MaxPayload)
	}
	var hdr [HeaderSize]byte
	hdr[0], hdr[1], hdr[2], hdr[3] = Magic0, Magic1, Magic2, Magic3
	hdr[4] = Version
	hdr[5] = f.Type
	binary.BigEndian.PutUint16(hdr[6:8], f.Flags)
	binary.BigEndian.PutUint32(hdr[8:12], f.SessionID)
	binary.BigEndian.PutUint32(hdr[12:16], uint32(len(f.Payload)))
	binary.BigEndian.PutUint32(hdr[16:20], f.Seq)
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	if len(f.Payload) == 0 {
		return nil
	}
	_, err := w.Write(f.Payload)
	return err
}

// ReadFrame reads one frame from r.
func ReadFrame(r io.Reader) (Frame, error) {
	var hdr [HeaderSize]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return Frame{}, err
	}
	if hdr[0] != Magic0 || hdr[1] != Magic1 || hdr[2] != Magic2 || hdr[3] != Magic3 {
		return Frame{}, fmt.Errorf("bad magic")
	}
	if hdr[4] != Version {
		return Frame{}, fmt.Errorf("unsupported version %d", hdr[4])
	}
	n := binary.BigEndian.Uint32(hdr[12:16])
	if n > MaxPayload {
		return Frame{}, fmt.Errorf("payload_len %d exceeds max", n)
	}
	payload := make([]byte, n)
	if n > 0 {
		if _, err := io.ReadFull(r, payload); err != nil {
			return Frame{}, err
		}
	}
	return Frame{
		Type:      hdr[5],
		Flags:     binary.BigEndian.Uint16(hdr[6:8]),
		SessionID: binary.BigEndian.Uint32(hdr[8:12]),
		Seq:       binary.BigEndian.Uint32(hdr[16:20]),
		Payload:   payload,
	}, nil
}
