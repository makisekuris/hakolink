package desktop

import "github.com/egoist/mygo/ui"

type removeDialog struct {
	open       bool
	name, path string
	issue      string
}

func (a *application) removeFileDialog(c *ui.Context) {
	d := &a.removal
	t := c.Theme()
	const title = "从列表删除文件？"
	const message = "将撤销这个文件的分享链接，清除它的下载记录。本机原文件会保留。"
	ui.Modal(c.Key("confirm-file-removal"), &d.open, func() {
		ui.Text(c, title).Role(ui.RoleHeading).FontSize(20).FontWeight(650).Shrink(0)
		ui.Text(c, message).Shrink(0)
		ui.Scroll(c.Key(d.path)).Shrink(1).Gap(4).Children(func() {
			ui.Text(c, d.name).FontWeight(600).Selectable()
			ui.Text(c, d.path).TextColor(t.TextMuted).FontSize(13).Selectable()
		})
		if d.issue != "" {
			ui.Text(c, d.issue).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13).
				MaxLines(2).TruncateMiddle().Tooltip(d.issue).Selectable().Shrink(0)
		}
		ui.Row(c).Shrink(0).Gap(8).Justify(ui.End).Children(func() {
			desktopButton(c, "取消", buttonOutline, false).AutoFocus().OnClick(func() { d.open = false })
			desktopButton(c, "确认删除", buttonDestructive, false).OnClick(a.confirmRemoval)
		})
	}).Width(460).Role(ui.RoleAlertDialog).Label(title).Description(message)
}

func (a *application) confirmRemoval() {
	d := &a.removal
	var err error
	if a.server != nil {
		err = a.server.Remove(d.path)
	} else {
		err = a.history.Remove(d.path)
	}
	if err != nil {
		d.issue = "删除失败。" + err.Error()
		return
	}
	d.open = false
}
