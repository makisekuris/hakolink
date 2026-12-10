package desktop

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/buildinfo"
)

type releaseStatus struct {
	checking bool
	update   buildinfo.Update
	err      error
}

func (a *application) checkRelease() {
	window := a.window
	if window == nil || a.release.checking {
		return
	}
	a.release = releaseStatus{checking: true}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		update, err := buildinfo.CheckUpdate(ctx)
		window.Update(func() {
			a.release = releaseStatus{update: update, err: err}
		})
	}()
}

var updateShield = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
	stroke-linecap="round" stroke-linejoin="round" stroke-width="2">
	<path d="M12 2 3.5 5.5v5.3c0 5 4 8.9 8.5 11.2 4.5-2.3 8.5-6.2 8.5-11.2V5.5z"/>
	<path d="M12 16V8m-3 3 3-3 3 3"/>
</svg>`))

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
			update := a.release.update
			label := "可更新 " + update.Version
			desktopButtonBase(c, buttonWarning, false).Gap(5).Padding(4, 8).MinHeight(28).
				Label(label).Tooltip("查看 " + update.Version + " 的发布页").Children(func() {
				ui.Icon(c, updateShield).Size(15, 15).AccessHidden(true)
				ui.Text(c, label).SingleLine()
			}).OnClick(func() {
				c.OpenURLThen(update.URL, func(err error) {
					if err != nil {
						a.report("无法打开发布页", err.Error())
					}
				})
			})
		}
	})
}
