package settings

import (
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/lan"
	"hakolink/internal/networkview"
)

// Keep the order and selection independent of the settings preview until OK.
type addressPicker struct {
	open       bool
	addresses  []lan.Address
	visibility networkview.Visibility
}

func (v View) addressDialog(c *ui.Context) {
	picker := &v.form.picker
	components.FormDialog(c.Key("address-picker"), &picker.open, locales.SettingsManageAddresses(), func() {
		ui.Text(c, locales.SettingsAddressHint()).
			FontSize(13).TextColor(c.Theme().TextMuted).Shrink(0)
	}, func() {
		for _, address := range picker.addresses {
			ip := address.Prefix.Addr().String()
			ui.Row(c.Key(ip)).AlignItems(ui.Center).Gap(7).MinHeight(26).Children(func() {
				show := picker.visibility.Visible(address)
				ui.Checkbox(c, &show, "").Label(locales.SettingsShowNetwork(locales.NetworkName(address))).
					Description(ip).Cursor(ui.CursorPointer).Shrink(0).
					OnChange(func() { picker.visibility.Set(address, show) })
				addressDetails(c, address)
			})
		}
	}, func() {
		components.Button(c, locales.CommonCancel(), components.Outline, false).OnClick(func() { picker.open = false })
		components.Button(c, locales.CommonConfirm(), components.Primary, false).OnClick(func() {
			v.form.visibility = picker.visibility
			picker.open = false
		})
	})
}
