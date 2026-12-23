package receive

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

// View adapts a receive Panel to the desktop's current service and callbacks.
// Server is a function so actions queued by an old frame cannot mutate a
// server that has already been stopped or replaced.
type View struct {
	*Panel
	Server     func() *share.Server
	Directory  string
	Downloads  string
	Choosing   bool
	OnStart    func(share.ReceivedFile)
	ShowLinks  func(path, title string)
	CloseLinks func(path string)
	Toast      func(string)
}

// Snapshot reads live sessions and samples upload rates. It also schedules
// the next rate and deadline repaint while the receive tab is not selected.
func (v View) Snapshot(c *ui.Context) []share.ReceiveSession {
	p := v.Panel
	server := v.Server()
	var live []share.ReceiveSession
	if server != nil {
		live = server.ReceiveSnapshot()
	}
	now := time.Now()
	p.rates.sample(server, live, now)
	if !p.rates.next.IsZero() {
		c.After(p.rates.next.Sub(now))
	}
	if len(live) > 0 {
		nextDay := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
		c.After(nextDay.Sub(now))
	}
	return live
}

// List renders the receive session list. live must be the snapshot returned
// by Snapshot for the current frame.
func (v View) List(c *ui.Context, live []share.ReceiveSession) {
	p := v.Panel
	rows := p.rows(live)
	hint := locales.ReceiveEmpty()
	if v.Server() == nil {
		hint = locales.ReceiveServiceRequired()
	}
	p.list.Key = func(i int) any { return rows[i].number }
	components.TransferList(c, &p.list, len(rows), components.TransferListOptions{
		Label:        locales.ReceiveSessionList(),
		ToolbarLabel: locales.ReceiveToolbar(),
		EmptyHint:    hint,
		AddLabel:     locales.ReceiveAdd(),
		AddDisabled:  v.Server() == nil || v.Directory == "" || v.Choosing,
		OnAdd:        func() { p.newForm(v.Directory, v.Downloads) },
	}, func(i int) {
		row := rows[i]
		v.sessionCard(c, row.ReceiveSession, row.number, i < len(live))
	})
}

// Dialogs renders the creation and removal dialogs owned by Panel.
func (v View) Dialogs(c *ui.Context) {
	v.removalDialog(c)
	v.formDialog(c)
}

func sessionName(number int) string { return locales.ReceiveSession(strconv.Itoa(number)) }

func (v View) sessionCard(c *ui.Context, session share.ReceiveSession, number int, live bool) {
	server := v.Server()
	name := sessionName(number)
	open := live && session.Status == share.ReceiveOpen
	state := locales.ReceiveClosed()
	if open {
		state = locales.ReceiveReceiving()
	} else if live && session.Status == share.ReceiveExpired {
		state = locales.ReceiveExpired()
	}
	deadline, hint := deadlineLabel(session, live, time.Now())
	components.TransferCard(c, ActiveCount(session.Files) > 0, func() {
		components.TransferTitle(c, name).Role(ui.RoleHeading)
		components.SummaryRow(c).Wrap().GapX(12).GapY(3).Children(func() {
			components.SummaryStatus(c, deadline, hint, state, open)
			ui.Text(c, locales.ReceiveLimit(transferfmt.ByteSize(uint64(session.MaxBytes)))).SingleLine()
		})
	}, func() {
		if live && session.Status == share.ReceiveExpired {
			v.renewButton(c.Key("renew"), number, session.LinkPath)
		} else {
			linkTitle := locales.ReceiveLink(name)
			components.ShareButton(c.Key("links"), linkTitle, open, func() {
				if server == nil || server != v.Server() {
					v.Toast(locales.ReceiveServiceChanged())
					return
				}
				v.ShowLinks(session.LinkPath, linkTitle)
			})
			toggle := v.statusSwitch(c.Key("receive-status"), name, session, open, live)
			if v.focusAfterRenew == number {
				toggle.Focus()
				v.focusAfterRenew = 0
			}
		}
		components.RemoveButton(c.Key("receive-remove"), name, false).OnClick(func() {
			v.removal = removalDialog{open: true, number: number, path: session.LinkPath, server: server}
		})
	}, func() {
		for _, file := range session.Files {
			ui.Divider(c)
			v.fileRow(c, file, open)
		}
	})
}

func (v View) statusSwitch(c *ui.Context, name string, session share.ReceiveSession, open, live bool) ui.Element {
	server := v.Server()
	value := open
	hint := locales.ReceiveCloseLinkHint()
	switch {
	case !live:
		hint = locales.ReceiveArchivedLinkHint()
	case !open:
		hint = locales.ReceiveReopenLinkHint()
	}
	return components.LinkSwitch(c.Key("receive-switch"), &value, open, !live || server == nil,
		locales.ReceiveLinkSwitch(name), hint).OnChange(func() {
		if server == nil || server != v.Server() || !server.SetReceiveOpen(session.LinkPath, value) {
			v.Toast(locales.ReceiveLinkUnavailable())
		}
	})
}

func deadlineLabel(session share.ReceiveSession, live bool, now time.Time) (string, string) {
	switch {
	case !live:
		return locales.ReceiveLastServiceStopped(), locales.ReceiveArchivedLinkHint()
	case !session.ExpiresAt.IsZero():
		return locales.ReceiveExpires(localMinute(session.ExpiresAt, now)), locales.LocalDateTime(session.ExpiresAt)
	case session.Status == share.ReceiveOpen:
		return locales.CommonNever(), locales.ReceiveNoExpiryNotice()
	default:
		return locales.ReceiveOriginalNever(), locales.ReceiveOriginalNeverHint()
	}
}
