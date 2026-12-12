package desktop

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/receive"
	"hakolink/internal/desktop/settings"
	"hakolink/internal/desktop/sharing"
	"hakolink/internal/share"
)

// The header divider, toolbar action and card borders share these two edges.
// The list needs extra room outside them to paint the card glow.
const windowMargin = 32

func (a *application) view(c *ui.Context) {
	c.SetTheme(components.Theme(c.Theme()))
	shares, receiver := a.sharingView(), a.receiveView()
	files := shares.Files(c, a.tab == 0)
	var logo ui.Element
	content := ui.Column(c).Fill().Gap(30).Children(func() {
		logo = a.windowHeader(c)
		ui.Column(c).Grow(1).Padding(0, windowMargin-components.ListInset, 18).Children(func() {
			a.transferTabs(c, files, shares, receiver)
		})
	})
	if intro := a.startupMark; intro != nil && !intro.done {
		intro.overlay(c, content, logo)
	}
	shares.Dialogs(c, files)
	receiver.Dialogs(c)
	if a.links.open && a.server != nil {
		if a.links.file.Path != "" {
			a.checkDownloadDialog(c)
		}
		if a.links.open {
			a.shareLinks(c, a.server.Links)
		}
	}
	if a.settings.Open {
		a.settingsPanel(c)
	}
	if a.toast != "" {
		c.Toast(a.toast)
		a.toast = ""
	}
	ui.Modal(c, &a.problem.open, func() {
		components.DialogTitle(c, a.problem.title)
		_, height := c.Size()
		components.DialogBody(c).MaxHeight(min(220, height/2)).Children(func() {
			ui.Text(c, a.problem.detail).Selectable()
		})
		components.Button(c, "好", components.Primary, false).AlignSelf(ui.End).MinWidth(68).OnClick(func() { a.problem.open = false })
	}).Width(470).Label(a.problem.title)
}

// A native file picker or menu may finish after a service restart.
func (a *application) currentServer() *share.Server { return a.server }

func (a *application) sharingView() sharing.View {
	return sharing.View{
		Panel: &a.sharing, Server: a.currentServer, History: a.history, Window: a.window,
		Report: a.report, CopyText: a.copyText,
		ShowLinks: func(file share.Share) {
			a.links = linkDialog{open: true, path: file.LinkPath, title: file.Name, file: file.File}
		},
	}
}

func (a *application) receiveView() receive.View {
	return receive.View{
		Panel: &a.receive, Server: a.currentServer,
		Directory: a.settings.Directory, Downloads: a.settings.Downloads, Choosing: a.settings.Choosing,
		OnStart: a.onReceiveStart(),
		ShowLinks: func(path, title string) {
			a.links = linkDialog{open: true, path: path, title: title}
		},
		CloseLinks: func(path string) {
			if a.links.path == path {
				a.links = linkDialog{}
			}
		},
		Toast: func(message string) { a.toast = message },
	}
}

func (a *application) settingsPanel(c *ui.Context) {
	v := settings.View{
		Panel: &a.settings, Server: a.server,
		NetworkIssue: a.networkIssue, StartErr: a.startErr, NotificationIssue: a.notifications.issue,
		Start: a.start, Stop: a.closeServer, Report: a.report, Version: a.settingsRelease,
		ApplyAppearance: func(source mygo.ThemeSource) {
			if a.window != nil {
				mygo.Theme.SetSource(source)
				a.updateAppIcon()
			}
		},
	}
	if a.history != nil {
		v.HistoryErr = a.history.Err()
	}
	v.Dialog(c)
}
