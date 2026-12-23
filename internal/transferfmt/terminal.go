package transferfmt

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	qrcode "github.com/skip2/go-qrcode"
)

// TerminalText keeps filenames, paths, interface labels and errors on one
// line. Apply it before adding terminal styles.
func TerminalText(text string) string {
	return strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || unicode.Is(unicode.Bidi_Control, c) || c == '\u2028' || c == '\u2029' {
			return utf8.RuneError
		}
		return c
	}, text)
}

// ProgressLabel returns the byte counts and the percentage used for the bar.
func ProgressLabel(sent, total uint64) (text string, percent int) {
	_, percent = Progress(sent, total)
	return fmt.Sprintf("%s / %s  %d%%", ByteSize(sent), ByteSize(total), percent), percent
}

// TerminalQR returns unstyled rows with a quiet zone and a trailing newline.
func TerminalQR(url string) (string, error) {
	// Level M keeps both receive and download links within an 80×24 terminal.
	code, err := qrcode.New(url, qrcode.Medium)
	if err != nil {
		return "", err
	}
	return code.ToSmallString(true), nil
}
