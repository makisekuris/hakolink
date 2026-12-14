package settings

import (
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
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
	components.FormDialog(c.Key("address-picker"), &picker.open, "管理地址", func() {
		ui.Text(c, "勾选默认显示的网卡。留空时仅显示本机地址。隐藏不影响监听。").
			FontSize(13).TextColor(c.Theme().TextMuted).Shrink(0)
	}, func() {
		for _, address := range picker.addresses {
			ip := address.Prefix.Addr().String()
			ui.Row(c.Key(ip)).AlignItems(ui.Center).Gap(7).MinHeight(26).Children(func() {
				show := picker.visibility.Visible(address)
				ui.Checkbox(c, &show, "").Label("默认显示 " + address.DisplayName()).
					Description(ip).Cursor(ui.CursorPointer).Shrink(0).
					OnChange(func() { picker.visibility.Set(address, show) })
				addressDetails(c, address)
			})
		}
	}, func() {
		components.Button(c, "取消", components.Outline, false).OnClick(func() { picker.open = false })
		components.Button(c, "确定", components.Primary, false).OnClick(func() {
			v.form.visibility = picker.visibility
			picker.open = false
		})
	})
}
