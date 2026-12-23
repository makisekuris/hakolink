package receive

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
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
	title := locales.ReceiveRemoveTitle()
	message := locales.ReceiveRemoveActiveDescription()
	if v.currentNumbers[d.path] != d.number {
		message = locales.ReceiveRemoveArchivedDescription()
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
			v.Toast(locales.ReceiveServiceChanged())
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
