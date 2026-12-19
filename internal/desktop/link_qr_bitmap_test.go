package desktop

import (
	"strings"
	"testing"
)

func TestLinkQRBitmap(t *testing.T) {
	for _, url := range []string{
		"http://10.0.0.1/s/QWERTYUIOPASDFGHJKLZXCVBNM",
		"http://192.168.1.7:7355/r/M8kQ",
		"http://192.168.1.7:7355/s/2b4f7c3e9a1d4f7b8c6e5d4a3b2c1d0e",
	} {
		bitmap, err := linkQRBitmap(url)
		if err != nil {
			t.Fatalf("linkQRBitmap(%q) returned an error: %v", url, err)
		}
		if bitmap == nil {
			t.Fatalf("linkQRBitmap(%q) returned a nil bitmap", url)
		}
		width, height := bitmap.Size()
		if width != height || width < 180 || width > 210 {
			t.Fatalf("linkQRBitmap(%q) size = %dx%d, want a square around 180-210 pixels", url, width, height)
		}
	}
}

func TestLinkQRBitmapEncodingError(t *testing.T) {
	if _, err := linkQRBitmap(strings.Repeat("x", 3000)); err == nil {
		t.Fatal("linkQRBitmap accepted a URL too long for a QR code")
	}
}
