# Sia Mac spike

Minimal macOS 13+ MyGo window that hardware-decodes H.264 / HEVC SMPTE
bars with a self-written VideoToolbox decoder and shows each
`CVPixelBuffer` through `ui.VideoEngine`.

```sh
cd mac/spike
CGO_ENABLED=0 go test ./...
go tool mygo build
open "build/darwin-arm64/Sia Mac spike.app"
```

MyGo 1.0.0-beta.16 builds with `CGO_ENABLED=0`, so the decoder uses
purego rather than cgo. Packet-level low-latency decode from MyGo RFC
#2375 is not in this beta; this spike owns that path.
