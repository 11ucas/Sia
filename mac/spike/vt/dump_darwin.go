//go:build darwin

package vt

import (
	"fmt"
	"unsafe"
)

// DumpNV12 copies the NV12 planes out of a decoded pixel buffer.
func DumpNV12(buf uintptr) (y, uv []byte, yStride, uvStride, w, h int, err error) {
	if err := load(); err != nil {
		return nil, nil, 0, 0, 0, 0, err
	}
	if cvPixelBufferLock(buf, 1) != 0 {
		return nil, nil, 0, 0, 0, 0, fmt.Errorf("vt: lock pixel buffer")
	}
	defer cvPixelBufferUnlock(buf, 1)
	w = int(cvPixelBufferGetWidth(buf))
	h = int(cvPixelBufferGetHeight(buf))
	yStride = int(cvPixelBufferPlaneStride(buf, 0))
	uvStride = int(cvPixelBufferPlaneStride(buf, 1))
	yb := cvPixelBufferPlaneBase(buf, 0)
	uvb := cvPixelBufferPlaneBase(buf, 1)
	if yb == nil || uvb == nil {
		return nil, nil, 0, 0, 0, 0, fmt.Errorf("vt: missing NV12 planes")
	}
	y = append([]byte(nil), unsafe.Slice((*byte)(yb), yStride*h)...)
	uv = append([]byte(nil), unsafe.Slice((*byte)(uvb), uvStride*((h+1)/2))...)
	return y, uv, yStride, uvStride, w, h, nil
}
