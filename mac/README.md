# Sia Mac client

macOS 13+ MyGo client. First launch shows a Sia pairing guide QR
(`SIA1:PAIR;…`), not the system `WIFI:T:ADB` wireless-debugging code.
After the phone shows a 6-digit pairing code, enter it here. Pairing and
connect use the platform `adb` when it is installed.

```sh
cd mac
CGO_ENABLED=0 go test ./...
go tool mygo vet .
go tool mygo build
open "build/darwin-arm64/Sia.app"
```

The existing hardware-decode spike stays in `mac/spike/`.
