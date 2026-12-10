package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"lanshare/assets"
	"lanshare/internal/buildinfo"
)

var brandLockup = ui.MustParseSVG([]byte(assets.LockupSVG))

var settingsGear = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none"
	stroke="currentColor" stroke-width="1.8" stroke-linejoin="round">
	<path d="M10.5 2H13.5L14 4.3 15.8 5.1 17.8 3.8 20.2 6.2 18.9 8.2 19.7 10 22 10.5
		V13.5L19.7 14 18.9 15.8 20.2 17.8 17.8 20.2 15.8 18.9 14 19.7 13.5 22
		H10.5L10 19.7 8.2 18.9 6.2 20.2 3.8 17.8 5.1 15.8 4.3 14 2 13.5
		V10.5L4.3 10 5.1 8.2 3.8 6.2 6.2 3.8 8.2 5.1 10 4.3Z"/>
	<circle cx="12" cy="12" r="3.2"/>
</svg>`))

func (a *application) windowHeader(c *ui.Context) {
	t := c.Theme()
	state, background := "网络服务未启动", t.SurfacePressed
	var networkNote string
	if a.server != nil {
		state = fmt.Sprintf("Listen on: %d", a.server.Port())
		background = t.Background.Mix(t.Success, .22)
		addresses := a.server.Addresses()
		if len(addresses) == 1 && addresses[0].Prefix.Addr().IsLoopback() {
			networkNote = "(仅本机)"
		} else if a.networkIssue != nil {
			networkNote = "(部分网络不可用)"
		}
	} else if a.startErr != nil {
		state = "启动失败"
	}

	// Native controls may occupy either side. Starting below them keeps
	// the header's margins the same in a window and in full screen.
	top := max(18, c.TitleBar().Bottom+4)
	ui.Column(c).Shrink(0).Padding(top, 32, 0).Gap(18).DragWindow().Children(func() {
		ui.Row(c).AlignItems(ui.End).Gap(10).Children(func() {
			ui.Image(c, brandLockup).Width(144).Padding(1, 6).Radius(4).Background(ui.Hex(lightBackground)).
				Role(ui.RoleHeading).Label(appName)
			ui.Text(c, "v"+buildinfo.Version()).SingleLine().FontSize(13).TextColor(t.TextMuted).Padding(3, 0)
			ui.Row(c).MarginStart(ui.Auto).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, state).SingleLine().FontSize(13).FontWeight(600).TextColor(t.Text).
					Padding(3, 8).Radius(12).Background(background).Role(ui.RoleStatus)
				if networkNote != "" {
					ui.Text(c, networkNote).SingleLine().FontSize(13).TextColor(t.TextMuted).Padding(3, 0)
				}
				if a.startErr != nil && ui.Button(c, "重试").Clicked() {
					a.start(c.Services().Invalidate)
				}
				ui.Button(c.Key("settings-button"), "").Size(36, 36).Padding(0).Radius(18).
					Label("设置").Tooltip("设置").Disabled(a.receive.choosing).OnClick(a.openSettings).
					Children(func() { ui.Icon(c, settingsGear).Size(20, 20) })
			})
		})
		ui.Divider(c).Role(ui.RoleSeparator)
	})
}
