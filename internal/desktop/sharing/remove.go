package sharing

import (
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
)

type removeDialog struct {
	open       bool
	name, path string
	issue      string
}

func (v View) removeFileDialog(c *ui.Context) {
	d := &v.removal
	const title = "从列表删除文件？"
	const message = "将撤销这个文件的分享链接，清除它的下载记录。本机原文件会保留。"
	components.ConfirmRemoval(c.Key("confirm-file-removal"), &d.open, title, message, func() {
		t := c.Theme()
		ui.Text(c, message).Shrink(0)
		components.DialogBody(c.Key(d.path)).Gap(4).Children(func() {
			ui.Text(c, d.name).FontWeight(600).Selectable()
			ui.Text(c, d.path).TextColor(t.TextMuted).FontSize(13).Selectable()
		})
		if d.issue != "" {
			ui.Text(c, d.issue).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13).
				MaxLines(2).TruncateMiddle().Tooltip(d.issue).Selectable().Shrink(0)
		}
	}, v.confirmRemoval)
}

func (v View) confirmRemoval() {
	d := &v.removal
	var err error
	if server := v.Server(); server != nil {
		err = server.Remove(d.path)
	} else {
		err = v.History.Remove(d.path)
	}
	if err != nil {
		d.issue = "删除失败。" + err.Error()
		return
	}
	d.open = false
}
