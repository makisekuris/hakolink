package desktop

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

type receiveRemoveDialog struct {
	open   bool
	number int
	path   string
}

func (a *application) receiveRemoveDialog(c *ui.Context) {
	d := &a.receiveRemoval
	const title = "从列表删除接收会话？"
	message := "此会话将停止接收新上传。已开始的上传可以继续，已保存的文件会保留。"
	if a.receive.currentNumbers[d.path] != d.number {
		message = "此会话已归档。删除记录后，已保存的文件会保留。"
	}
	ui.Modal(c.Key("confirm-receive-removal"), &d.open, func() {
		ui.Text(c, title).Role(ui.RoleHeading).FontSize(20).FontWeight(650).Shrink(0)
		ui.Text(c, receiveSessionName(d.number)).FontWeight(600).Shrink(0)
		ui.Text(c, message).Shrink(0)
		ui.Row(c).Shrink(0).Gap(8).Justify(ui.End).Children(func() {
			desktopButton(c, "取消", buttonOutline, false).AutoFocus().OnClick(func() { d.open = false })
			desktopButton(c, "确认删除", buttonDestructive, false).OnClick(a.confirmReceiveRemoval)
		})
	}).Width(460).Role(ui.RoleAlertDialog).Label(title).Description(message)
}

func (a *application) confirmReceiveRemoval() {
	d := &a.receiveRemoval
	if a.receive.currentNumbers[d.path] == d.number {
		a.server.RemoveReceive(d.path)
		delete(a.receive.currentNumbers, d.path)
		if a.links.path == d.path {
			a.links = linkDialog{}
		}
	} else {
		a.receive.previous = slices.DeleteFunc(a.receive.previous, func(row receiveRow) bool {
			return row.number == d.number
		})
	}
	d.open = false
}
