//go:build darwin

package vt

import (
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Frame is a decoded picture left in a CVPixelBuffer, typically NV12 on
// an IOSurface.
type Frame struct {
	PixelBuffer uintptr
	Width       int
	Height      int
	Hardware    bool
}

// Release drops the decoder's retain of the pixel buffer.
func (f *Frame) Release() {
	if f == nil || f.PixelBuffer == 0 {
		return
	}
	cvPixelBufferRelease(f.PixelBuffer)
	f.PixelBuffer = 0
}

// Decoder is a VideoToolbox decompression session.
type Decoder struct {
	session  uintptr
	format   uintptr
	hardware bool
	width    int
	height   int
	ref      uintptr
}

type pending struct {
	frame *Frame
	err   error
}

var (
	sessionsMu sync.Mutex
	sessions   = map[uintptr]*pending{}
	nextRef    uintptr
	cbOnce     sync.Once
)

func installCallback() {
	cbOnce.Do(func() {
		decodeCallback = purego.NewCallback(func(refcon, frameRef uintptr, status int32, flags uint32, image uintptr) {
			sessionsMu.Lock()
			p := sessions[refcon]
			sessionsMu.Unlock()
			if p == nil {
				return
			}
			if status != 0 {
				p.err = fmt.Errorf("vt: decode status %d", status)
				return
			}
			if image == 0 {
				p.err = fmt.Errorf("vt: decoder gave no picture")
				return
			}
			cvPixelBufferRetain(image)
			p.frame = &Frame{
				PixelBuffer: image,
				Width:       int(cvPixelBufferGetWidth(image)),
				Height:      int(cvPixelBufferGetHeight(image)),
			}
		})
	})
}

// NewDecoder opens a hardware VideoToolbox session for stream.
func NewDecoder(codec Codec, stream *Stream) (*Decoder, error) {
	if err := load(); err != nil {
		return nil, err
	}
	installCallback()
	format, err := formatDescription(codec, stream)
	if err != nil {
		return nil, err
	}
	d := &Decoder{format: format}
	if err := d.openSession(true); err != nil {
		if err2 := d.openSession(false); err2 != nil {
			cfRelease(format)
			return nil, err
		}
	}
	_ = vtSessionSetProperty(d.session, kVTDecompressionPropertyKey_RealTime, kCFBooleanTrue)
	d.hardware = sessionHardware(d.session)
	sz := cmFormatGetDimensions(format)
	d.width, d.height = int(sz.W), int(sz.H)
	return d, nil
}

func (d *Decoder) openSession(requireHW bool) error {
	if d.session != 0 {
		vtSessionInvalidate(d.session)
		cfRelease(d.session)
		d.session = 0
	}
	hwKey := kVTVideoDecoderSpecification_EnableHardwareAcceleratedVideoDecoder
	if requireHW {
		hwKey = kVTVideoDecoderSpecification_RequireHardwareAcceleratedVideoDecoder
	}
	spec := cfDict(hwKey, kCFBooleanTrue)
	defer cfRelease(spec)

	pix := cfNumberSInt32(pixelFormat420v)
	defer cfRelease(pix)
	iosurf := cfDict()
	defer cfRelease(iosurf)
	attrs := cfDict(
		kCVPixelBufferPixelFormatTypeKey, pix,
		kCVPixelBufferIOSurfacePropertiesKey, iosurf,
		kCVPixelBufferMetalCompatibilityKey, kCFBooleanTrue,
	)
	defer cfRelease(attrs)

	sessionsMu.Lock()
	nextRef++
	d.ref = nextRef
	sessions[d.ref] = &pending{}
	sessionsMu.Unlock()

	record := &vtCallbackRecord{callback: decodeCallback, refcon: d.ref}
	var session uintptr
	st := vtSessionCreate(0, d.format, spec, attrs, record, &session)
	if st != 0 || session == 0 {
		sessionsMu.Lock()
		delete(sessions, d.ref)
		sessionsMu.Unlock()
		return fmt.Errorf("vt: VTDecompressionSessionCreate %d", st)
	}
	d.session = session
	return nil
}

func formatDescription(codec Codec, stream *Stream) (uintptr, error) {
	var sets [][]byte
	switch codec {
	case H264:
		sets = [][]byte{stream.SPS, stream.PPS}
	case HEVC:
		sets = [][]byte{stream.VPS, stream.SPS, stream.PPS}
	default:
		return 0, fmt.Errorf("vt: unsupported codec %q", codec)
	}
	var pinner runtime.Pinner
	defer pinner.Unpin()
	ptrs := make([]*byte, len(sets))
	sizes := make([]uint, len(sets))
	for i, s := range sets {
		if len(s) == 0 {
			return 0, fmt.Errorf("vt: empty parameter set")
		}
		pinner.Pin(&s[0])
		ptrs[i] = &s[0]
		sizes[i] = uint(len(s))
	}
	pinner.Pin(&ptrs[0])
	pinner.Pin(&sizes[0])
	var format uintptr
	var st int32
	if codec == H264 {
		st = cmVideoFormatH264(0, uint(len(sets)), &ptrs[0], &sizes[0], 4, &format)
	} else {
		st = cmVideoFormatHEVC(0, uint(len(sets)), &ptrs[0], &sizes[0], 4, 0, &format)
	}
	if st != 0 || format == 0 {
		return 0, fmt.Errorf("vt: format description %d", st)
	}
	return format, nil
}

// Decode submits one access unit and waits for its picture.
func (d *Decoder) Decode(au AccessUnit) (*Frame, error) {
	if d.session == 0 {
		return nil, fmt.Errorf("vt: decoder closed")
	}
	if len(au.Data) == 0 {
		return nil, fmt.Errorf("vt: empty access unit")
	}
	var block uintptr
	st := cmBlockBufferCreate(0, 0, uint(len(au.Data)), 0, 0, 0, uint(len(au.Data)), 0, &block)
	if st != 0 || block == 0 {
		return nil, fmt.Errorf("vt: CMBlockBufferCreateWithMemoryBlock %d", st)
	}
	defer cfRelease(block)
	if st := cmBlockBufferReplace(unsafe.Pointer(&au.Data[0]), block, 0, uint(len(au.Data))); st != 0 {
		return nil, fmt.Errorf("vt: CMBlockBufferReplaceDataBytes %d", st)
	}
	size := uint(len(au.Data))
	timing := cmSampleTiming{
		Duration:         cmTime{Value: 1, Timescale: 60, Flags: 1},
		PresentationTime: cmTime{Value: 0, Timescale: 60, Flags: 1},
		DecodeTime:       cmTime{Flags: 0},
	}
	var sbuf uintptr
	st = cmSampleBufferCreateReady(0, block, d.format, 1, 1, &timing, 1, &size, &sbuf)
	if st != 0 || sbuf == 0 {
		return nil, fmt.Errorf("vt: CMSampleBufferCreateReady %d", st)
	}
	defer cfRelease(sbuf)

	sessionsMu.Lock()
	p := sessions[d.ref]
	if p != nil {
		p.frame, p.err = nil, nil
	}
	sessionsMu.Unlock()

	var info uint32
	st = vtSessionDecode(d.session, sbuf, decodeAsync, 0, &info)
	if st != 0 {
		return nil, fmt.Errorf("vt: VTDecompressionSessionDecodeFrame %d", st)
	}
	if st := vtSessionWait(d.session); st != 0 {
		return nil, fmt.Errorf("vt: WaitForAsynchronousFrames %d", st)
	}
	sessionsMu.Lock()
	frame, err := p.frame, p.err
	p.frame, p.err = nil, nil
	sessionsMu.Unlock()
	if err != nil {
		return nil, err
	}
	if frame == nil {
		return nil, fmt.Errorf("vt: no picture after decode")
	}
	frame.Hardware = d.hardware
	return frame, nil
}

// Hardware reports whether the session is using a hardware decoder.
func (d *Decoder) Hardware() bool { return d != nil && d.hardware }

// Close tears down the session.
func (d *Decoder) Close() error {
	if d == nil {
		return nil
	}
	if d.session != 0 {
		vtSessionWait(d.session)
		vtSessionInvalidate(d.session)
		cfRelease(d.session)
		d.session = 0
	}
	if d.format != 0 {
		cfRelease(d.format)
		d.format = 0
	}
	if d.ref != 0 {
		sessionsMu.Lock()
		delete(sessions, d.ref)
		sessionsMu.Unlock()
		d.ref = 0
	}
	return nil
}

func sessionHardware(session uintptr) bool {
	var val uintptr
	if vtSessionCopyProperty(session, kVTDecompressionPropertyKey_UsingHardwareAcceleratedVideoDecoder, 0, &val) != 0 || val == 0 {
		return false
	}
	defer cfRelease(val)
	return cfBooleanGetValue(val)
}

// PixelFormat returns the CoreVideo pixel format of buf.
func PixelFormat(buf uintptr) uint32 {
	if buf == 0 {
		return 0
	}
	return cvPixelBufferGetPixelFormat(buf)
}

// IOSurface returns the IOSurface backing buf, or 0.
func IOSurface(buf uintptr) uintptr {
	if buf == 0 {
		return 0
	}
	return cvPixelBufferGetIOSurface(buf)
}
