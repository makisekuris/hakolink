package desktop

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"

	"lanshare/internal/share"
)

const preferencesKey = "transfers"

type transferPreferences struct {
	Port      uint16 `json:"preferredPort"`
	Directory string `json:"receiveDirectory,omitempty"`
}

type settingsForm struct {
	port, directory string
	issue           string
}

func (a *application) loadPreferences() {
	a.preferredPort = share.DefaultPort
	var prefs transferPreferences
	if !preferences.Get(preferencesKey, &prefs) {
		return
	}
	if prefs.Port != 0 {
		a.preferredPort = prefs.Port
	}
	if filepath.IsAbs(prefs.Directory) {
		a.receive.directory = prefs.Directory
	}
}

func (a *application) openSettings() {
	a.form = settingsForm{port: strconv.Itoa(int(a.preferredPort)), directory: a.receive.directory}
	a.settingsOpen = true
}

func (a *application) saveSettings() bool {
	port, err := strconv.ParseUint(strings.TrimSpace(a.form.port), 10, 16)
	if err != nil || port == 0 {
		a.form.issue = "首选端口必须是 1 到 65535 之间的整数。"
		return false
	}
	if a.preferredPort != uint16(port) || a.receive.directory != a.form.directory {
		prefs := transferPreferences{Port: uint16(port)}
		if a.form.directory != a.receive.downloads {
			prefs.Directory = a.form.directory
		}
		if err := preferences.Set(preferencesKey, prefs); err != nil {
			a.form.issue = "无法保存设置：" + err.Error()
			return false
		}
		a.preferredPort, a.receive.directory = prefs.Port, a.form.directory
	}
	a.form.port = strconv.Itoa(int(a.preferredPort))
	a.form.issue = ""
	return true
}

func (a *application) settingsPanel(c *ui.Context) {
	t := c.Theme()
	width, _ := c.Size()
	ui.Modal(c.Key("settings"), &a.settingsOpen, func() {
		ui.Text(c, "设置").Role(ui.RoleHeading).FontSize(20).FontWeight(650).Shrink(0)
		ui.Scroll(c.Key("settings-fields")).Width(min(530, width-92)).Shrink(1).
			Gap(14).Dividers(1, t.Border).Children(func() {
			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, "首选端口").Role(ui.RoleHeading).FontWeight(600)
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
				ui.Text(c, "接收文件夹").Role(ui.RoleHeading).FontWeight(600)
				ui.Text(c, "保存后，新开启的接收链接将使用此文件夹。").FontSize(13).TextColor(t.TextMuted)
				ui.Row(c).Gap(10).Children(func() {
					dir := a.form.directory
					if dir == "" {
						dir = "请选择接收文件夹"
					}
					ui.Text(c, dir).Grow(1).FontSize(14).SingleLine().TruncateMiddle().Selectable().Tooltip(dir)
					ui.Button(c, "选择文件夹…").Shrink(0).Disabled(a.receive.choosing).OnClick(a.chooseReceiveDirectory)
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
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				ui.Button(c, "取消").OnClick(func() { a.settingsOpen = false })
				ui.PrimaryButton(c, "保存设置").Disabled(a.receive.choosing).OnClick(func() {
					if a.saveSettings() {
						a.settingsOpen = false
					}
				})
			})
		})
	}).Label("设置")
}

func (a *application) serviceSettings(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, "共享服务").Role(ui.RoleHeading).FontWeight(600)
		description := "启动服务时会查找可用网卡。"
		if a.server != nil {
			description = "停止服务会中断传输并使现有链接失效。重新启动时会再次查找网卡。"
		}
		ui.Text(c, description).FontSize(13).TextColor(t.TextMuted)
		ui.Row(c).Gap(10).Children(func() {
			if a.server == nil {
				ui.Text(c, "未运行").Grow(1).TextColor(t.TextMuted)
				label := "启动服务"
				if a.form.port != strconv.Itoa(int(a.preferredPort)) || a.form.directory != a.receive.directory {
					label = "保存并启动"
				}
				if ui.Button(c, label).Disabled(a.receive.choosing).Clicked() && a.saveSettings() {
					a.start(c.Services().Invalidate)
				}
			} else {
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					for _, address := range a.server.Addresses() {
						ui.Textf(c, "%s　%s", address.DisplayName(), address.Prefix.Addr()).FontSize(13).Selectable()
					}
				})
				if ui.Button(c, "停止服务").Clicked() {
					if err := a.closeServer(); err != nil {
						a.report("关闭服务时发生错误", err.Error())
					}
				}
			}
		})
		if a.startErr != nil {
			ui.Text(c, "启动失败："+a.startErr.Error()).Role(ui.RoleAlert).TextColor(t.Danger).Selectable()
		}
		if a.networkIssue != nil {
			ui.Text(c, "部分网络不可用："+a.networkIssue.Error()).Role(ui.RoleStatus).TextColor(t.TextMuted).Selectable()
		}
	})
}
