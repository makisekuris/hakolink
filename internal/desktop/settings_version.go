package desktop

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/buildinfo"
)

func (a *application) settingsRelease(c *ui.Context) {
	t := c.Theme()
	const fontSize = 12
	const versionColumns = 15
	version := "v" + buildinfo.Version()
	versionWidth, _ := c.MeasureText(0, ui.Span{Text: strings.Repeat("0", versionColumns), Font: "monospace", Size: fontSize})
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, version).Font("monospace").FontSize(fontSize).Width(versionWidth).Shrink(0).
			SingleLine().TruncateMiddle().TextColor(t.TextMuted).Tooltip(version)
		switch {
		case a.release.checking:
			ui.Text(c, "正在检查版本…").Role(ui.RoleStatus).FontSize(fontSize).TextColor(t.TextMuted)
		case a.release.err != nil:
			ui.Text(c, "无法检查版本").Role(ui.RoleStatus).FontSize(fontSize).TextColor(t.TextMuted).Tooltip(a.release.err.Error())
		case a.release.update.Version == "":
			ui.Text(c, "当前为最新版本").Role(ui.RoleStatus).FontSize(fontSize).TextColor(t.TextMuted)
		default:
			a.releaseBadge(c, false)
		}
	})
}
