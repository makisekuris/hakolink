package receive

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/share"
)

type removalDialog struct {
	open   bool
	number int
	path   string
	server *share.Server
}

func (v View) removalDialog(c *ui.Context) {
	d := &v.removal
	const title = "从列表删除接收会话？"
	message := "此会话将停止接收新上传。已开始的上传可以继续，已保存的文件会保留。"
	if v.currentNumbers[d.path] != d.number {
		message = "此会话已归档。删除记录后，已保存的文件会保留。"
	}
	components.ConfirmRemoval(c.Key("confirm-receive-removal"), &d.open, title, message, func() {
		ui.Text(c, sessionName(d.number)).FontWeight(600).Shrink(0)
		ui.Text(c, message).Shrink(0)
	}, v.confirmRemoval)
}

func (v View) confirmRemoval() {
	d := &v.removal
	if v.currentNumbers[d.path] == d.number {
		if d.server == nil || d.server != v.Server() {
			v.Toast("会话状态已变更，请查看当前状态")
			return
		}
		d.server.RemoveReceive(d.path)
		delete(v.currentNumbers, d.path)
		v.CloseLinks(d.path)
	} else {
		v.previous = slices.DeleteFunc(v.previous, func(row sessionRow) bool {
			return row.number == d.number
		})
	}
	d.open = false
}
