//go:build !darwin

package vt

import "fmt"

// Frame is a decoded picture. On non-Apple platforms the spike has no decoder.
type Frame struct {
	PixelBuffer uintptr
	Width       int
	Height      int
	Hardware    bool
}

func (f *Frame) Release() {}

// Decoder is unavailable off Darwin.
type Decoder struct{}

func NewDecoder(codec Codec, stream *Stream) (*Decoder, error) {
	return nil, fmt.Errorf("vt: VideoToolbox is only available on macOS")
}

func (d *Decoder) Decode(au AccessUnit) (*Frame, error) {
	return nil, fmt.Errorf("vt: VideoToolbox is only available on macOS")
}

func (d *Decoder) Close() error { return nil }

func (d *Decoder) Hardware() bool { return false }
