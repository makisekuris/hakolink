package desktop

import (
	"github.com/egoist/mygo/ui"

	"hakolink/internal/buildinfo"
)

func (a *application) settingsPanel(c *ui.Context) {
	t := c.Theme()
	width, _ := c.Size()
	ui.Modal(c.Key("settings"), &a.settingsOpen, func() {
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Shrink(0).Children(func() {
			const height = 26
			ui.Text(c, "设置").Role(ui.RoleHeading).FontSize(20).FontWeight(650).
				Height(height).FixedLineHeight(height)
			logo := brandLockup(t)
			logoWidth, logoHeight := logo.Size()
			const repositoryLabel = "打开 HakoLink 的 GitHub 仓库"
			logoLink := ui.ButtonBase(c.Key("settings-repository")).Role(ui.RoleLink).Radius(t.Radius).
				Label(repositoryLabel).Tooltip(repositoryLabel).Cursor(ui.CursorPointer)
			if logoLink.Hovered() {
				logoLink.Background(t.SurfaceHover)
			}
			logoLink.Children(func() {
				ui.Image(c, logo).Size(height*logoWidth/logoHeight, height).AccessHidden(true)
			}).OnClick(func() {
				c.OpenURLThen(buildinfo.RepositoryURL, func(err error) {
					if err != nil {
						a.report("无法打开 GitHub 仓库", err.Error())
					}
				})
			})
		})
		ui.Scroll(c.Key("settings-fields")).Width(min(530, width-92)).Shrink(1).
			Padding(0, t.ScrollbarStyle.Resolve(t).TrackWidth, 2, 0).
			Gap(8).Dividers(1, t.Border).Children(func() {
			a.appearanceSettings(c)
			ui.Column(c).Gap(6).Children(func() {
				settingsHeading(c, "首选端口")
				ui.Text(c, "下次启动服务时使用。端口被占用时会自动选择空闲端口。").FontSize(13).TextColor(t.TextMuted)
				ui.Row(c).Gap(10).Children(func() {
					ui.TextInput(c.Key("preferred-port"), &a.form.port).Label("首选 HTTP 端口").Width(88).Height(34)
					ui.Spacer(c)
					if a.server != nil {
						ui.Textf(c, "当前端口 %d", a.server.Port()).FontFeatures("tnum").TextColor(t.TextMuted)
					}
				})
			})
			ui.Column(c).Gap(6).Children(func() {
				settingsHeading(c, "接收文件夹")
				ui.Text(c, "保存后，新开启的接收链接将使用此文件夹。").FontSize(13).TextColor(t.TextMuted)
				ui.Row(c).AlignItems(ui.Stretch).Gap(10).Children(func() {
					dir := a.form.directory
					if dir == "" {
						dir = "请选择接收文件夹"
					}
					ui.Text(c, dir).Grow(1).MinWidth(0).FontSize(14).SingleLine().TruncateMiddle().
						Padding(6, 10).Radius(t.Radius).Background(t.SurfacePressed).Selectable().Tooltip(dir)
					desktopButton(c, "选择文件夹…", buttonPrimary, a.receive.choosing).OnClick(a.chooseReceiveDirectory)
				})
				if issue := a.receive.notificationIssue; issue != "" {
					ui.Text(c, issue).FontSize(13).TextColor(t.TextMuted).Selectable()
				}
			})
			a.serviceSettings(c)
			if a.history != nil {
				if err := a.history.Err(); err != nil {
					ui.Text(c, "下载记录未能保存："+err.Error()).Role(ui.RoleAlert).TextColor(t.Danger).Selectable()
				}
			}
		})
		if a.form.issue != "" {
			ui.Text(c, a.form.issue).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13).
				MaxLines(2).Tooltip(a.form.issue).Shrink(0)
		}
		ui.Column(c).Gap(t.Space(3)).Shrink(0).Children(func() {
			ui.Divider(c)
			ui.Row(c).Wrap().AlignItems(ui.Center).Gap(8).Children(func() {
				a.settingsRelease(c)
				ui.Row(c).MarginStart(ui.Auto).Gap(8).Children(func() {
					desktopButton(c, "取消", buttonOutline, false).OnClick(func() { a.settingsOpen = false })
					desktopButton(c, "保存设置", buttonPrimary, a.receive.choosing).OnClick(func() {
						if a.saveSettings() {
							a.settingsOpen = false
						}
					})
				})
			})
		})
	}).Label("设置")
}

func settingsHeading(c *ui.Context, title string) {
	ui.Text(c, title).Role(ui.RoleHeading).FontSize(c.Theme().FontSize + 1).FontWeight(600)
}
