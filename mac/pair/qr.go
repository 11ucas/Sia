package pair

import (
	"fmt"

	qrcode "github.com/skip2/go-qrcode"
)

// QRPNG encodes payload as a PNG QR code.
func QRPNG(payload string, size int) ([]byte, error) {
	if payload == "" {
		return nil, fmt.Errorf("empty QR payload")
	}
	if size <= 0 {
		size = 256
	}
	png, err := qrcode.Encode(payload, qrcode.Medium, size)
	if err != nil {
		return nil, err
	}
	return png, nil
}
