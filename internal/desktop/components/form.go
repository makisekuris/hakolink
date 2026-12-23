package components

import (
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/locales"
)

// FormDialogWidth keeps input columns aligned across transfer dialogs.
const FormDialogWidth = 490

// FormDialog keeps the lead (such as the selected file) and actions visible
// while the fields scroll independently.
func FormDialog(c *ui.Context, open *bool, title string, lead, fields, actions func()) {
	ui.Modal(c, open, func() {
		DialogTitle(c, title)
		if lead != nil {
			lead()
		}
		DialogBody(c.Key("fields")).Children(fields)
		DialogActions(c, actions)
	}).Width(FormDialogWidth).Label(title)
}

// Field keeps the input column fixed when a preview or switch precedes it.
func Field(c *ui.Context, key, title, hint string, value *string, beforeInput func()) ui.Element {
	var input, label, description ui.Element
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			label = ui.Text(c, title).Bold()
			if hint != "" {
				description = ui.Text(c, hint).FontSize(13).TextColor(c.Theme().TextMuted)
			}
		})
		if beforeInput != nil {
			beforeInput()
		}
		input = ui.TextInput(c.Key(key), value).LabelledBy(label).DescribedBy(description).
			Size(112, 34).Shrink(0)
	})
	return input
}

func FieldError(c *ui.Context, input ui.Element, err error) ui.Element {
	if err == nil {
		return ui.Element{}
	}
	message := ui.Text(c, locales.Error(err)).Role(ui.RoleAlert).TextColor(c.Theme().Danger).FontSize(13)
	input.Invalid(true).ErrorMessage(message).BorderColor(c.Theme().Danger)
	return message
}
