package settings

import (
	"fmt"
	"maps"
	"strings"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/lan"
	"hakolink/internal/networkview"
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

func addressDetails(c *ui.Context, address lan.Address) {
	t := c.Theme()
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
}

func serviceAddresses(c *ui.Context, addresses []lan.Address) {
	ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
		for _, address := range addresses {
			ui.Row(c.Key(address.Prefix.Addr().String())).AlignItems(ui.Center).Gap(7).Children(func() {
				addressDetails(c, address)
			})
		}
	})
}

func (v View) runningService(c *ui.Context, addresses []lan.Address) {
	primary, other := networkview.GroupAddresses(addresses, v.form.visibility)
	ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		heading(c, "共享服务")
		if len(addresses) <= 1 {
			return
		}
		hint := fmt.Sprintf("选择默认显示的网卡，当前隐藏 %d 个地址", len(other))
		button := components.Button(c.Key("manage-addresses"), "管理地址…", components.Outline, false)
		button.HasPopup(ui.PopupDialog).Description(hint).Tooltip(hint).OnClick(func() {
			v.form.picker = addressPicker{
				open:       true,
				addresses:  append(primary, other...),
				visibility: maps.Clone(v.form.visibility),
			}
		})
	})
	ui.Text(c, "停止服务会暂停共享下载并结束接收链接。重新启动服务后会沿用原共享链接。").
		FontSize(13).TextColor(c.Theme().TextMuted)
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		serviceAddresses(c, primary)
		if components.Button(c, "停止服务", components.Destructive, false).Clicked() {
			if err := v.Stop(); err != nil {
				v.Report("关闭服务时发生错误", err.Error())
			}
		}
	})
}

func (v View) service(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Gap(6).Children(func() {
		if v.Server != nil {
			v.runningService(c, v.Server.Addresses())
		} else {
			heading(c, "共享服务")
			ui.Text(c, "启动服务时会查找可用网卡。").FontSize(13).TextColor(t.TextMuted)
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, "未运行").Grow(1).TextColor(t.TextMuted)
				label := "启动服务"
				if v.changed() {
					label = "保存并启动"
				}
				if components.Button(c, label, components.Outline, v.Choosing).Clicked() && v.save() {
					v.Start(c.Services().Invalidate)
				}
			})
		}
		if v.StartErr != nil {
			ui.Text(c, "启动失败："+v.StartErr.Error()).Role(ui.RoleAlert).TextColor(t.Danger).Selectable()
		}
		if v.NetworkIssue != nil {
			ui.Text(c, "部分网络不可用："+v.NetworkIssue.Error()).Role(ui.RoleStatus).TextColor(t.TextMuted).Selectable()
		}
	})
}
