package sharing

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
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
	issue      string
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
	title := "从列表删除文件？"
	message := "将撤销这个文件的分享链接，清除它的下载记录。本机原文件会保留。"
	if len(d.selected) > 0 {
		title = "从列表删除选中的文件？"
		message = fmt.Sprintf("将撤销所选 %d 个文件的分享链接并清除下载记录。分组和本机原文件会保留。", len(d.selected))
	}
	components.ConfirmRemoval(c.Key("confirm-file-removal"), &d.open, title, message, func() {
		t := c.Theme()
		ui.Text(c, message).Shrink(0)
		if n := len(d.selected); n > 0 {
			ui.List(c.Key("selected-files"), &d.list, n, func(i int) {
				file := d.selected[i].File
				ui.Text(c, file.Path).SingleLine().TruncateMiddle().Tooltip(file.Path).Padding(6, 8)
			}).Label("待删除的共享文件").Height(float32(min(n, 4)*34)).Shrink(1).Border(1, t.Border).Radius(8)
		} else {
			components.DialogBody(c.Key(d.path)).Gap(4).Children(func() {
				ui.Text(c, d.name).FontWeight(600).Selectable()
				ui.Text(c, d.path).TextColor(t.TextMuted).FontSize(13).Selectable()
			})
		}
		if d.issue != "" {
			ui.Text(c, d.issue).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13).
				MaxLines(2).TruncateMiddle().Tooltip(d.issue).Selectable().Shrink(0)
		}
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
		d.issue = "删除失败。" + err.Error()
		return
	}
	v.selected = nil
	d.open = false
}
