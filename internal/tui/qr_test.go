package tui

import (
	"image/color"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	qrcode "github.com/skip2/go-qrcode"
)

func TestTerminalQRModules(t *testing.T) {
	modules := map[rune][2]bool{
		' ': {}, '▀': {true, false}, '▄': {false, true}, '█': {true, true},
	}
	style := ansi.NewStyle().ForegroundColor(color.Black).BackgroundColor(color.White)
	var q terminalQR
	for _, url := range []string{
		"http://192.168.100.210:54678/r/AbCd",
		"http://192.168.100.211:54678/r/AbCd",
		"http://192.168.100.211:54678/s/abcdefghijklmnopqrstuvwxyz",
	} {
		code, err := qrcode.New(url, qrcode.Medium)
		if err != nil {
			t.Fatal(err)
		}
		bits := code.Bitmap()
		lines := q.render(url, 80, 22)
		if len(lines) != (len(bits)+1)/2 || len(lines) > 22 {
			t.Fatalf("%s: got %d rows for %d modules", url, len(lines), len(bits))
		}
		for i, line := range lines {
			plain := ansi.Strip(line)
			if line != style.Styled(plain) || ansi.StringWidth(line) != len(bits) {
				t.Fatalf("%s: unexpected colors or width on row %d: %q", url, i, line)
			}
			y := 2 * i
			for x, cell := range []rune(plain) {
				want := [2]bool{bits[y][x], y+1 < len(bits) && bits[y+1][x]}
				if got, ok := modules[cell]; !ok || got != want {
					t.Fatalf("%s: cell (%d, %d) = %q, want %v", url, x, i, cell, want)
				}
			}
		}
	}
}

func TestTerminalQRResize(t *testing.T) {
	const url = "http://10.0.0.1:7355/r/AbCd"
	var q terminalQR
	lines := q.render(url, 80, 22)
	width, height := ansi.StringWidth(lines[0]), len(lines)
	for _, size := range [][2]int{{width - 1, height}, {width, height - 1}, {1, 1}} {
		got := q.render(url, size[0], size[1])
		if len(got) != 1 || ansi.StringWidth(got[0]) > size[0] ||
			(size[0] > 1 && !strings.Contains(got[0], "放大终端")) {
			t.Errorf("resize to %v: %q", size, got)
		}
	}
	if got := q.render(url, width, 0); len(got) != 0 {
		t.Errorf("rendered %d rows without space", len(got))
	}
	if got := q.render(url, width, height); len(got) != height || &got[0] != &lines[0] {
		t.Fatal("resizing to an exact fit did not reuse the cached code")
	}
}

func TestTerminalQREncodingError(t *testing.T) {
	var q terminalQR
	for _, invalid := range []string{"", strings.Repeat("x", 4000)} {
		if got := q.render(invalid, 24, 1); len(got) != 1 || ansi.StringWidth(got[0]) > 24 ||
			!strings.Contains(got[0], "无法生成二维码") {
			t.Fatalf("invalid input: %q", got)
		}
		if got := q.render("http://10.0.0.1:7355/r/AbCd", 80, 22); len(got) < 2 {
			t.Fatalf("valid URL after encoding failure: %q", got)
		}
	}
}
