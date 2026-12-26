//go:build darwin

package vt

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var (
	loadOnce sync.Once
	loadErr  error

	cfRelease                 func(uintptr)
	cfRetain                  func(uintptr) uintptr
	cfBooleanGetValue         func(uintptr) bool
	cfDictionaryCreate        func(allocator uintptr, keys, values *uintptr, n int, keyCB, valCB uintptr) uintptr
	cfDictionaryCreateMutable func(allocator uintptr, capacity int, keyCB, valCB uintptr) uintptr
	cfDictionarySetValue      func(dict, key, value uintptr)
	cfNumberCreate            func(allocator uintptr, theType int, valuePtr unsafe.Pointer) uintptr

	cvPixelBufferRetain         func(uintptr) uintptr
	cvPixelBufferRelease        func(uintptr)
	cvPixelBufferGetWidth       func(uintptr) uint
	cvPixelBufferGetHeight      func(uintptr) uint
	cvPixelBufferGetIOSurface   func(uintptr) uintptr
	cvPixelBufferGetPixelFormat func(uintptr) uint32
	cvPixelBufferLock           func(uintptr, uint64) int32
	cvPixelBufferUnlock         func(uintptr, uint64) int32
	cvPixelBufferPlaneBase      func(uintptr, uint) unsafe.Pointer
	cvPixelBufferPlaneStride    func(uintptr, uint) uint

	cmVideoFormatH264         func(allocator uintptr, count uint, ptrs **byte, sizes *uint, nalHeaderLen int32, out *uintptr) int32
	cmVideoFormatHEVC         func(allocator uintptr, count uint, ptrs **byte, sizes *uint, nalHeaderLen int32, extensions uintptr, out *uintptr) int32
	cmFormatGetDimensions     func(uintptr) cgSize
	cmBlockBufferCreate       func(allocator, memory uintptr, length uint, blockAlloc uintptr, custom uintptr, offset, dataLen uint, flags uint32, out *uintptr) int32
	cmBlockBufferReplace      func(src unsafe.Pointer, buf uintptr, offset, length uint) int32
	cmSampleBufferCreateReady func(allocator, data, format uintptr, samples int, timingCount int, timing *cmSampleTiming, sizeCount int, sizes *uint, out *uintptr) int32

	vtSessionCreate       func(alloc, format, spec, attrs uintptr, record *vtCallbackRecord, out *uintptr) int32
	vtSessionDecode       func(session, sbuf uintptr, flags uint32, frameRef uintptr, infoOut *uint32) int32
	vtSessionWait         func(session uintptr) int32
	vtSessionInvalidate   func(session uintptr)
	vtSessionCopyProperty func(session, key, allocator uintptr, out *uintptr) int32
	vtSessionSetProperty  func(session, key, value uintptr) int32

	kCFAllocatorNull                uintptr
	kCFBooleanTrue                  uintptr
	kCFBooleanFalse                 uintptr
	kCFTypeDictionaryKeyCallBacks   uintptr
	kCFTypeDictionaryValueCallBacks uintptr

	kCVPixelBufferPixelFormatTypeKey                                    uintptr
	kCVPixelBufferIOSurfacePropertiesKey                                uintptr
	kCVPixelBufferMetalCompatibilityKey                                 uintptr
	kVTDecompressionPropertyKey_UsingHardwareAcceleratedVideoDecoder    uintptr
	kVTDecompressionPropertyKey_RealTime                                uintptr
	kVTVideoDecoderSpecification_EnableHardwareAcceleratedVideoDecoder  uintptr
	kVTVideoDecoderSpecification_RequireHardwareAcceleratedVideoDecoder uintptr

	decodeCallback uintptr
)

type cgSize struct{ W, H float64 }

type cmTime struct {
	Value     int64
	Timescale int32
	Flags     uint32
	Epoch     int64
}

type cmSampleTiming struct {
	Duration         cmTime
	PresentationTime cmTime
	DecodeTime       cmTime
}

type vtCallbackRecord struct {
	callback, refcon uintptr
}

const (
	kCFNumberSInt32Type = 3
	pixelFormat420v     = 0x34323076
	decodeAsync         = 1 << 0
)

func load() error {
	loadOnce.Do(func() {
		defer func() {
			if v := recover(); v != nil {
				loadErr = fmt.Errorf("vt: load frameworks: %v", v)
			}
		}()
		open := func(path string) uintptr {
			h, err := purego.Dlopen(path, purego.RTLD_GLOBAL|purego.RTLD_NOW)
			if err != nil {
				panic(err)
			}
			return h
		}
		cf := open("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation")
		cv := open("/System/Library/Frameworks/CoreVideo.framework/CoreVideo")
		cm := open("/System/Library/Frameworks/CoreMedia.framework/CoreMedia")
		vt := open("/System/Library/Frameworks/VideoToolbox.framework/VideoToolbox")
		_ = open("/System/Library/Frameworks/Foundation.framework/Foundation")

		purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
		purego.RegisterLibFunc(&cfRetain, cf, "CFRetain")
		purego.RegisterLibFunc(&cfBooleanGetValue, cf, "CFBooleanGetValue")
		purego.RegisterLibFunc(&cfDictionaryCreate, cf, "CFDictionaryCreate")
		purego.RegisterLibFunc(&cfDictionaryCreateMutable, cf, "CFDictionaryCreateMutable")
		purego.RegisterLibFunc(&cfDictionarySetValue, cf, "CFDictionarySetValue")
		purego.RegisterLibFunc(&cfNumberCreate, cf, "CFNumberCreate")

		purego.RegisterLibFunc(&cvPixelBufferRetain, cv, "CVPixelBufferRetain")
		purego.RegisterLibFunc(&cvPixelBufferRelease, cv, "CVPixelBufferRelease")
		purego.RegisterLibFunc(&cvPixelBufferGetWidth, cv, "CVPixelBufferGetWidth")
		purego.RegisterLibFunc(&cvPixelBufferGetHeight, cv, "CVPixelBufferGetHeight")
		purego.RegisterLibFunc(&cvPixelBufferGetIOSurface, cv, "CVPixelBufferGetIOSurface")
		purego.RegisterLibFunc(&cvPixelBufferGetPixelFormat, cv, "CVPixelBufferGetPixelFormatType")
		purego.RegisterLibFunc(&cvPixelBufferLock, cv, "CVPixelBufferLockBaseAddress")
		purego.RegisterLibFunc(&cvPixelBufferUnlock, cv, "CVPixelBufferUnlockBaseAddress")
		purego.RegisterLibFunc(&cvPixelBufferPlaneBase, cv, "CVPixelBufferGetBaseAddressOfPlane")
		purego.RegisterLibFunc(&cvPixelBufferPlaneStride, cv, "CVPixelBufferGetBytesPerRowOfPlane")

		purego.RegisterLibFunc(&cmVideoFormatH264, cm, "CMVideoFormatDescriptionCreateFromH264ParameterSets")
		purego.RegisterLibFunc(&cmVideoFormatHEVC, cm, "CMVideoFormatDescriptionCreateFromHEVCParameterSets")
		purego.RegisterLibFunc(&cmFormatGetDimensions, cm, "CMVideoFormatDescriptionGetDimensions")
		purego.RegisterLibFunc(&cmBlockBufferCreate, cm, "CMBlockBufferCreateWithMemoryBlock")
		purego.RegisterLibFunc(&cmBlockBufferReplace, cm, "CMBlockBufferReplaceDataBytes")
		purego.RegisterLibFunc(&cmSampleBufferCreateReady, cm, "CMSampleBufferCreateReady")

		purego.RegisterLibFunc(&vtSessionCreate, vt, "VTDecompressionSessionCreate")
		purego.RegisterLibFunc(&vtSessionDecode, vt, "VTDecompressionSessionDecodeFrame")
		purego.RegisterLibFunc(&vtSessionWait, vt, "VTDecompressionSessionWaitForAsynchronousFrames")
		purego.RegisterLibFunc(&vtSessionInvalidate, vt, "VTDecompressionSessionInvalidate")
		purego.RegisterLibFunc(&vtSessionCopyProperty, vt, "VTSessionCopyProperty")
		purego.RegisterLibFunc(&vtSessionSetProperty, vt, "VTSessionSetProperty")

		constant := func(lib uintptr, name string) uintptr {
			p, err := purego.Dlsym(lib, name)
			if err != nil {
				panic(err)
			}
			return *(*uintptr)(cptr(p))
		}
		addr := func(lib uintptr, name string) uintptr {
			p, err := purego.Dlsym(lib, name)
			if err != nil {
				panic(err)
			}
			return p
		}
		kCFAllocatorNull = constant(cf, "kCFAllocatorNull")
		kCFBooleanTrue = constant(cf, "kCFBooleanTrue")
		kCFBooleanFalse = constant(cf, "kCFBooleanFalse")
		kCFTypeDictionaryKeyCallBacks = addr(cf, "kCFTypeDictionaryKeyCallBacks")
		kCFTypeDictionaryValueCallBacks = addr(cf, "kCFTypeDictionaryValueCallBacks")

		kCVPixelBufferPixelFormatTypeKey = constant(cv, "kCVPixelBufferPixelFormatTypeKey")
		kCVPixelBufferIOSurfacePropertiesKey = constant(cv, "kCVPixelBufferIOSurfacePropertiesKey")
		kCVPixelBufferMetalCompatibilityKey = constant(cv, "kCVPixelBufferMetalCompatibilityKey")
		kVTDecompressionPropertyKey_UsingHardwareAcceleratedVideoDecoder = constant(vt, "kVTDecompressionPropertyKey_UsingHardwareAcceleratedVideoDecoder")
		kVTDecompressionPropertyKey_RealTime = constant(vt, "kVTDecompressionPropertyKey_RealTime")
		kVTVideoDecoderSpecification_EnableHardwareAcceleratedVideoDecoder = constant(vt, "kVTVideoDecoderSpecification_EnableHardwareAcceleratedVideoDecoder")
		kVTVideoDecoderSpecification_RequireHardwareAcceleratedVideoDecoder = constant(vt, "kVTVideoDecoderSpecification_RequireHardwareAcceleratedVideoDecoder")

		if objc.GetClass("NSObject") == 0 {
			panic("Foundation missing")
		}
	})
	return loadErr
}

func cptr(a uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&a)) }

func cfDict(pairs ...uintptr) uintptr {
	n := len(pairs) / 2
	keys := make([]uintptr, n)
	vals := make([]uintptr, n)
	for i := 0; i < n; i++ {
		keys[i] = pairs[i*2]
		vals[i] = pairs[i*2+1]
	}
	var kp, vp *uintptr
	if n > 0 {
		kp, vp = &keys[0], &vals[0]
	}
	return cfDictionaryCreate(0, kp, vp, n, kCFTypeDictionaryKeyCallBacks, kCFTypeDictionaryValueCallBacks)
}

func cfNumberSInt32(v int32) uintptr {
	return cfNumberCreate(0, kCFNumberSInt32Type, unsafe.Pointer(&v))
}
