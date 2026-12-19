package desktop

import (
	"image/color"

	"github.com/egoist/mygo/ui"
	qrcode "github.com/skip2/go-qrcode"
)

// The centered logo covers part of the code, so keep its size and recovery level together.
const (
	qrLogoOverlaySize = 32             // Logical pixels, including the white backing.
	qrRecoveryLevel   = qrcode.Highest // Level H.
)

func linkQRBitmap(url string) (*ui.Bitmap, error) {
	code, err := qrcode.New(url, qrRecoveryLevel)
	if err != nil {
		return nil, err
	}
	code.ForegroundColor = color.Gray{Y: 0x40}
	code.BackgroundColor = color.White

	// Keep each module on whole pixels. Version 5 is already 45 modules
	// across including the quiet zone, too wide at five pixels per module.
	pixelsPerModule := 5
	if code.VersionNumber >= 5 {
		pixelsPerModule = 4
	}
	return ui.NewBitmap(code.Image(-pixelsPerModule)).Pixelated(), nil
}
