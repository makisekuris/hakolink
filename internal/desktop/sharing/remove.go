package sharing

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/history"
)

func styleRemovalAction(c *ui.Context, action ui.Element, highlighted bool) {
	colors := components.ButtonColors(c.Theme(), components.Destructive)
	fill, ink, border := colors.Fill, colors.Ink, colors.Border
	if highlighted {
		fill = c.Theme().Danger.Mix(ui.RGB(0, 0, 0), .12)
		ink, border = ui.Hex("#ffffff"), fill
	}
	action.Background(fill).TextColor(ink).BorderColor(border)
}

type removeDialog struct {
	open       bool
	name, path string
	selected   []history.Summary
	list       ui.ListState
	issue      error
}

func (v View) removeSelected() {
	files := v.selected.files()
	slices.SortFunc(files, func(a, b history.Summary) int {
		return strings.Compare(a.File.Path, b.File.Path)
	})
	v.removal = removeDialog{open: true, selected: files}
}

func (v View) removeFileDialog(c *ui.Context) {
	d := &v.removal
	if !d.open {
		return
	}
	title := locales.SelectionRemoveFileTitle()
	message := locales.SelectionRemoveFileMessage()
	if len(d.selected) > 0 {
		title = locales.SelectionRemoveSelectedTitle()
		message = locales.SelectionRemoveSelectedMessage(len(d.selected))
	}
	components.ConfirmRemoval(c.Key("confirm-file-removal"), &d.open, title, message, func() {
		t := c.Theme()
		components.DialogBody(c.Key("removal-body")).MaxHeight(260).Children(func() {
			ui.Text(c, message)
			if n := len(d.selected); n > 0 {
				ui.List(c.Key("selected-files"), &d.list, n, func(i int) {
					file := d.selected[i].File
					ui.Text(c, file.Path).SingleLine().TruncateMiddle().Tooltip(file.Path).Padding(6, 8)
				}).Label(locales.SelectionPendingFiles()).Height(float32(min(n, 4)*34)).Shrink(1).Border(1, t.Border).Radius(8)
			} else {
				ui.Column(c.Key(d.path)).Gap(4).Children(func() {
					ui.Text(c, d.name).FontWeight(600).Selectable()
					ui.Text(c, d.path).TextColor(t.TextMuted).FontSize(13).Selectable()
				})
			}
			if d.issue != nil {
				issue := locales.SelectionRemoveFailed(locales.Error(d.issue))
				ui.Text(c, issue).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13).
					Tooltip(issue).Selectable().Shrink(0)
			}
		})
	}, v.confirmRemoval)
	if !d.open {
		v.removal = removeDialog{}
	}
}

func (v View) confirmRemoval() {
	d := &v.removal
	var err error
	server := v.Server()
	if len(d.selected) > 0 {
		if server != nil {
			err = server.RemoveFiles(d.selected)
		} else {
			err = v.History.RemoveFiles(d.selected)
		}
	} else if server != nil {
		err = server.Remove(d.path)
	} else {
		err = v.History.Remove(d.path)
	}
	if err != nil {
		d.issue = err
		return
	}
	v.selected = nil
	d.open = false
}
