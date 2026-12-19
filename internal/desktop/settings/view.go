package settings

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hakolink/internal/buildinfo"
	"hakolink/internal/desktop/components"
	"hakolink/internal/share"
)

// View receives the current service state and the window's actions for one frame.
type View struct {
	*Panel
	Server                             *share.Server
	StartErr, NetworkIssue, HistoryErr error
	NotificationIssue                  string
	Start                              func(invalidate func())
	Stop                               func() error
	OpenFolder                         func(string) error
	ApplyAppearance                    func(mygo.ThemeSource)
	Report                             func(title, detail string)
	Version                            func(*ui.Context)
}

func (v View) chooseDirectory() {
	v.Choosing = true
	v.PickDirectory(v.form.directory, func(path string, err error) {
		v.Choosing = false
		if !v.Open {
			return
		}
		if err != nil {
			v.Report("无法选择接收文件夹", err.Error())
		} else if path != "" {
			v.form.directory = path
		}
	})
}

func (v View) openDataDirectory() {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		v.Report("无法获取数据目录", err.Error())
		return
	}
	if err := v.OpenFolder(dir); err != nil {
		v.Report("无法打开数据目录", err.Error())
	}
}

func (v View) Dialog(c *ui.Context) {
	t := c.Theme()
	ui.Modal(c.Key("settings"), &v.Open, func() {
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Shrink(0).Children(func() {
			const height = 26
			components.DialogTitle(c, "设置").
				Height(height).FixedLineHeight(height)
			logo := components.BrandLockup(t)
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
						v.Report("无法打开 GitHub 仓库", err.Error())
					}
				})
			})
		})
		components.DialogBody(c.Key("settings-fields")).Children(func() {
			// Separators belong to the content column, clear of the scrollbar.
			ui.Column(c).Gap(16).Dividers(1, t.Border).Children(func() {
				v.sections(c)
			})
		})
		if v.form.issue != "" {
			ui.Text(c, v.form.issue).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13).
				MaxLines(2).Tooltip(v.form.issue).Shrink(0)
		}
		v.footer(c)
	}).Width(570).Label("设置")
	v.addressDialog(c)
}

func (v View) sections(c *ui.Context) {
	t := c.Theme()
	v.appearance(c)
	ui.Column(c).Gap(6).Children(func() {
		heading(c, "首选端口")
		ui.Text(c, "下次启动服务时使用。端口被占用时会自动选择空闲端口。").FontSize(13).TextColor(t.TextMuted)
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.TextInput(c.Key("preferred-port"), &v.form.port).Label("首选 HTTP 端口").Width(88).Height(34)
			ui.Spacer(c)
			if v.Server != nil {
				ui.Textf(c, "当前端口 %d", v.Server.Port()).FontFeatures("tnum").TextColor(t.TextMuted)
			}
		})
	})
	ui.Column(c).Gap(6).Children(func() {
		heading(c, "接收文件夹")
		ui.Text(c, "保存后，新开启的接收链接将使用此文件夹。").FontSize(13).TextColor(t.TextMuted)
		ui.Row(c).AlignItems(ui.Stretch).Gap(10).Children(func() {
			dir := v.form.directory
			if dir == "" {
				dir = "请选择接收文件夹"
			}
			ui.Text(c, dir).Grow(1).MinWidth(0).FontSize(14).SingleLine().TruncateMiddle().
				Padding(6, 10).Radius(t.Radius).Background(t.SurfacePressed).Selectable().Tooltip(dir)
			components.Button(c, "选择文件夹…", components.Primary, v.Choosing).OnClick(v.chooseDirectory)
		})
		if issue := v.NotificationIssue; issue != "" {
			ui.Text(c, issue).FontSize(13).TextColor(t.TextMuted).Selectable()
		}
	})
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Text(c, "设置和共享历史保存在这里。").Grow(1).MinWidth(0).
			FontSize(13).TextColor(t.TextMuted)
		components.Button(c, "打开数据目录", components.Outline, false).OnClick(v.openDataDirectory)
	})
	v.service(c)
	if err := v.HistoryErr; err != nil {
		ui.Text(c, "下载记录未能保存："+err.Error()).Role(ui.RoleAlert).TextColor(t.Danger).Selectable()
	}
}

func (v View) footer(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Gap(t.Space(3)).Shrink(0).Children(func() {
		ui.Divider(c).Role(ui.RoleSeparator)
		ui.Row(c).Wrap().AlignItems(ui.Center).Gap(8).Children(func() {
			v.Version(c)
			components.DialogActions(c, func() {
				components.Button(c, "取消", components.Outline, false).OnClick(func() { v.Open = false })
				components.Button(c, "保存设置", components.Primary, v.Choosing).OnClick(func() {
					if v.save() {
						v.Open = false
					}
				})
			}).MarginStart(ui.Auto)
		})
	})
}

func heading(c *ui.Context, title string) {
	ui.Text(c, title).Role(ui.RoleHeading).FontSize(c.Theme().FontSize + 1).FontWeight(600)
}
