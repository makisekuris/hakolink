package components

import (
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/locales"
)

func DialogTitle(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).Role(ui.RoleHeading).FontSize(20).FontWeight(650).Shrink(0)
}

// DialogBody places the scrollbar in the modal padding. The content keeps the
// same edges as the heading and footer whether it overflows or not.
func DialogBody(c *ui.Context) ui.Element {
	t := c.Theme()
	track := t.ScrollbarStyle.Resolve(t).TrackWidth
	return ui.Scroll(c).Shrink(1).Margin(0, -track, 0, 0).Padding(0, track, 0, 0).Gap(8)
}

func DialogActions(c *ui.Context, actions func()) ui.Element {
	return ui.Row(c).Shrink(0).Gap(8).Justify(ui.End).Children(actions)
}

// ConfirmRemoval leaves the target, consequences and any retry error to the
// caller. Only a successful removal should dismiss the dialog.
func ConfirmRemoval(c *ui.Context, open *bool, title, description string, content, confirm func()) {
	ui.Modal(c, open, func() {
		DialogTitle(c, title)
		content()
		DialogActions(c, func() {
			Button(c, locales.CommonCancel(), Outline, false).AutoFocus().OnClick(func() { *open = false })
			Button(c, locales.CommonDelete(), Destructive, false).OnClick(confirm)
		})
	}).Width(460).Role(ui.RoleAlertDialog).Label(title).Description(description)
}
