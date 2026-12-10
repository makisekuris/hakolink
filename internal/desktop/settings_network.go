package desktop

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"lanshare/internal/lan"
)

var wifiIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
	stroke-width="2" stroke-linecap="round">
	<path d="M2 9a16 16 0 0 1 20 0M5.5 13a10.5 10.5 0 0 1 13 0M9 17a5 5 0 0 1 6 0"/>
	<circle cx="12" cy="20" r="1" fill="currentColor" stroke="none"/>
</svg>`))

var lanIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
	stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
	<path d="M4 5h16v10h-5v4H9v-4H4zM8 5v3m4-3v3m4-3v3"/>
</svg>`))

func serviceAddresses(c *ui.Context, addresses []lan.Address) {
	t := c.Theme()
	ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
		for _, address := range addresses {
			ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
				name := address.DisplayName()
				icon := lanIcon
				device := strings.ToLower(address.Interface)
				if address.Label == "Wi-Fi" || strings.HasPrefix(device, "wi-fi") || strings.HasPrefix(device, "wl") {
					icon = wifiIcon
				}
				ui.Icon(c, icon).Size(15, 15).Shrink(0).TextColor(t.TextMuted).AccessHidden(true)
				ui.Text(c, name).FontSize(13).FontWeight(650).MinWidth(0).
					SingleLine().TruncateMiddle().Selectable().Tooltip(name)
				ui.Box(c).Grow(1).MinWidth(8).Height(1).BorderWidth(1, 0, 0, 0).
					BorderColor(t.TextMuted.Alpha(.55)).BorderStyle(ui.BorderDashed).AccessHidden(true)
				ui.Text(c, address.Prefix.Addr().String()).Font("monospace").FontSize(13).Shrink(0).SingleLine().Selectable()
			})
		}
	})
}

func (a *application) serviceSettings(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Gap(6).Children(func() {
		settingsHeading(c, "共享服务")
		description := "启动服务时会查找可用网卡。"
		if a.server != nil {
			description = "停止服务会中断传输并使现有链接失效。重新启动时会再次查找网卡。"
		}
		ui.Text(c, description).FontSize(13).TextColor(t.TextMuted)
		ui.Row(c).AlignItems(ui.Start).Gap(14).Children(func() {
			if a.server == nil {
				ui.Text(c, "未运行").Grow(1).TextColor(t.TextMuted)
				label := "启动服务"
				if a.form.port != strconv.Itoa(int(a.preferredPort)) || a.form.directory != a.receive.directory {
					label = "保存并启动"
				}
				if desktopButton(c, label, buttonOutline, a.receive.choosing).Clicked() && a.saveSettings() {
					a.start(c.Services().Invalidate)
				}
			} else {
				serviceAddresses(c, a.server.Addresses())
				if desktopButton(c, "停止服务", buttonDestructive, false).Clicked() {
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
