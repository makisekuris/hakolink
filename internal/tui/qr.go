package tui

import (
	"image/color"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"hakolink/internal/transferfmt"
)

type terminalQR struct {
	url   string
	lines []string
	err   error
}

// render returns read-only rows. A resize can hide the code without invalidating it.
func (q *terminalQR) render(url string, width, height int) []string {
	if width < 1 || height < 1 {
		return nil
	}
	if q.url != url || (q.lines == nil && q.err == nil) {
		q.url = url
		q.lines, q.err = qrLines(url)
	}
	if q.err != nil {
		return []string{failed.Styled(ansi.Truncate("无法生成二维码："+q.err.Error(), width, "…"))}
	}
	if height < len(q.lines) || width < ansi.StringWidth(q.lines[0]) {
		return []string{warning.Styled(ansi.Truncate("请放大终端窗口以显示二维码", width, "…"))}
	}
	return q.lines
}

func qrLines(url string) ([]string, error) {
	code, err := transferfmt.TerminalQR(url)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSuffix(code, "\n"), "\n")
	style := ansi.NewStyle().ForegroundColor(color.Black).BackgroundColor(color.White)
	for i, line := range lines {
		lines[i] = style.Styled(line)
	}
	return lines, nil
}
