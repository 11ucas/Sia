package vt

import (
	"fmt"
)

// Codec is a packet video codec the spike decodes.
type Codec string

const (
	H264 Codec = "h264"
	HEVC Codec = "hevc"
)

// AccessUnit is one compressed picture: length-prefixed NAL units, as
// VideoToolbox takes them, plus whether it is a keyframe.
type AccessUnit struct {
	Data []byte
	Key  bool
}

// Stream is an Annex-B elementary stream split into parameter sets and
// access units.
type Stream struct {
	Codec Codec
	VPS   []byte
	SPS   []byte
	PPS   []byte
	Units []AccessUnit
}

// ParseAnnexB splits an Annex-B H.264 or HEVC elementary stream.
func ParseAnnexB(data []byte, codec Codec) (*Stream, error) {
	nals := splitNAL(data)
	if len(nals) == 0 {
		return nil, fmt.Errorf("vt: no NAL units")
	}
	s := &Stream{Codec: codec}
	var cur [][]byte
	hasVCL := false
	flush := func() {
		if len(cur) == 0 {
			return
		}
		s.Units = append(s.Units, AccessUnit{Data: lengthPrefixed(cur), Key: isKeyAU(codec, cur)})
		cur = nil
		hasVCL = false
	}
	for _, nal := range nals {
		if len(nal) == 0 {
			continue
		}
		switch codec {
		case H264:
			t := nal[0] & 0x1f
			switch t {
			case 7:
				s.SPS = append([]byte(nil), nal...)
			case 8:
				s.PPS = append([]byte(nil), nal...)
			case 9: // AUD
				flush()
			case 6, 12: // SEI, filler
				cur = append(cur, nal)
			default:
				if t >= 1 && t <= 5 {
					if hasVCL {
						flush()
					}
					hasVCL = true
				}
				cur = append(cur, nal)
			}
		case HEVC:
			if len(nal) < 2 {
				continue
			}
			t := (nal[0] >> 1) & 0x3f
			switch t {
			case 32:
				s.VPS = append([]byte(nil), nal...)
			case 33:
				s.SPS = append([]byte(nil), nal...)
			case 34:
				s.PPS = append([]byte(nil), nal...)
			case 35: // AUD
				flush()
			case 39, 40: // prefix/suffix SEI
				cur = append(cur, nal)
			default:
				if t <= 31 {
					if hasVCL {
						flush()
					}
					hasVCL = true
				}
				cur = append(cur, nal)
			}
		default:
			return nil, fmt.Errorf("vt: unsupported codec %q", codec)
		}
	}
	flush()
	if codec == H264 && (len(s.SPS) == 0 || len(s.PPS) == 0) {
		return nil, fmt.Errorf("vt: H.264 stream missing SPS/PPS")
	}
	if codec == HEVC && (len(s.VPS) == 0 || len(s.SPS) == 0 || len(s.PPS) == 0) {
		return nil, fmt.Errorf("vt: HEVC stream missing VPS/SPS/PPS")
	}
	if len(s.Units) == 0 {
		return nil, fmt.Errorf("vt: no access units")
	}
	return s, nil
}

func splitNAL(data []byte) [][]byte {
	var nals [][]byte
	i := 0
	for i < len(data) {
		start, sc := findStart(data, i)
		if start < 0 {
			break
		}
		nalStart := start + sc
		next, _ := findStart(data, nalStart)
		end := len(data)
		if next >= 0 {
			end = next
		}
		nal := data[nalStart:end]
		if len(nal) > 0 {
			nals = append(nals, nal)
		}
		if next < 0 {
			break
		}
		i = next
	}
	return nals
}

func findStart(data []byte, from int) (int, int) {
	for i := from; i+3 <= len(data); i++ {
		if data[i] == 0 && data[i+1] == 0 {
			if data[i+2] == 1 {
				return i, 3
			}
			if i+4 <= len(data) && data[i+2] == 0 && data[i+3] == 1 {
				return i, 4
			}
		}
	}
	return -1, 0
}

func lengthPrefixed(nals [][]byte) []byte {
	n := 0
	for _, nal := range nals {
		n += 4 + len(nal)
	}
	out := make([]byte, 0, n)
	for _, nal := range nals {
		out = append(out, byte(len(nal)>>24), byte(len(nal)>>16), byte(len(nal)>>8), byte(len(nal)))
		out = append(out, nal...)
	}
	return out
}

// AccessUnitFromAnnexB converts one Annex-B access unit into the
// length-prefixed form VideoToolbox takes.
func AccessUnitFromAnnexB(data []byte, codec Codec) (AccessUnit, error) {
	nals := splitNAL(data)
	if len(nals) == 0 {
		return AccessUnit{}, fmt.Errorf("vt: no NAL units")
	}
	return AccessUnit{Data: lengthPrefixed(nals), Key: isKeyAU(codec, nals)}, nil
}

// StreamFromConfig builds a decoder stream from Annex-B parameter sets.
func StreamFromConfig(config []byte, codec Codec) (*Stream, error) {
	s := &Stream{Codec: codec}
	for _, nal := range splitNAL(config) {
		if len(nal) == 0 {
			continue
		}
		switch codec {
		case H264:
			switch nal[0] & 0x1f {
			case 7:
				s.SPS = append([]byte(nil), nal...)
			case 8:
				s.PPS = append([]byte(nil), nal...)
			}
		case HEVC:
			if len(nal) < 2 {
				continue
			}
			switch (nal[0] >> 1) & 0x3f {
			case 32:
				s.VPS = append([]byte(nil), nal...)
			case 33:
				s.SPS = append([]byte(nil), nal...)
			case 34:
				s.PPS = append([]byte(nil), nal...)
			}
		}
	}
	if codec == H264 && (len(s.SPS) == 0 || len(s.PPS) == 0) {
		return nil, fmt.Errorf("vt: config missing SPS/PPS")
	}
	if codec == HEVC && (len(s.VPS) == 0 || len(s.SPS) == 0 || len(s.PPS) == 0) {
		return nil, fmt.Errorf("vt: config missing VPS/SPS/PPS")
	}
	return s, nil
}

func isKeyAU(codec Codec, nals [][]byte) bool {
	for _, nal := range nals {
		if len(nal) == 0 {
			continue
		}
		switch codec {
		case H264:
			if nal[0]&0x1f == 5 {
				return true
			}
		case HEVC:
			if len(nal) < 2 {
				continue
			}
			t := (nal[0] >> 1) & 0x3f
			if t >= 16 && t <= 21 {
				return true
			}
		}
	}
	return false
}
