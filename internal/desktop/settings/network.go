package settings

import (
	"maps"
	"strings"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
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
	name := locales.NetworkName(address)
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
		heading(c, locales.SettingsService())
		if len(addresses) <= 1 {
			return
		}
		hint := locales.SettingsHiddenAddresses(len(other))
		button := components.Button(c.Key("manage-addresses"), locales.SettingsManageAddressesButton(), components.Outline, false)
		button.HasPopup(ui.PopupDialog).Description(hint).Tooltip(hint).OnClick(func() {
			v.form.picker = addressPicker{
				open:       true,
				addresses:  append(primary, other...),
				visibility: maps.Clone(v.form.visibility),
			}
		})
	})
	ui.Text(c, locales.SettingsStopDescription()).
		FontSize(13).TextColor(c.Theme().TextMuted)
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		serviceAddresses(c, primary)
		if components.Button(c, locales.SettingsStopService(), components.Destructive, false).Clicked() {
			if err := v.Stop(); err != nil {
				v.Report(locales.SettingsStopFailed(), locales.Error(err))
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
			heading(c, locales.SettingsService())
			ui.Text(c, locales.SettingsStartDescription()).FontSize(13).TextColor(t.TextMuted)
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, locales.SettingsNotRunning()).Grow(1).TextColor(t.TextMuted)
				label := locales.SettingsStartService()
				if v.changed() {
					label = locales.SettingsSaveAndStart()
				}
				if components.Button(c, label, components.Outline, v.Choosing).Clicked() && v.save() {
					v.Start(c.Services().Invalidate)
				}
			})
		}
		if v.StartErr != nil {
			ui.Text(c, locales.SettingsStartFailed(locales.Error(v.StartErr))).Role(ui.RoleAlert).TextColor(t.Danger).Selectable()
		}
		if v.NetworkIssue != nil {
			ui.Text(c, locales.SettingsNetworkUnavailable(locales.Error(v.NetworkIssue))).Role(ui.RoleStatus).TextColor(t.TextMuted).Selectable()
		}
	})
}
