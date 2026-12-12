// Package receive manages incoming transfer sessions and their desktop controls.
package receive

import (
	"github.com/egoist/mygo/ui"

	"hakolink/internal/share"
)

// Panel owns receive-tab state. Its zero value is ready for use.
type Panel struct {
	list            ui.ListState
	form            form
	rates           rates
	previous        []sessionRow   // Sessions from stopped servers, newest first.
	currentNumbers  map[string]int // A path can be reused after the server restarts.
	focusAfterRenew int
	lastNumber      int
	removal         removalDialog
}

type sessionRow struct {
	share.ReceiveSession
	number int
}

func (p *Panel) sessionNumber(linkPath string) int {
	if number := p.currentNumbers[linkPath]; number != 0 {
		return number
	}
	if p.currentNumbers == nil {
		p.currentNumbers = make(map[string]int)
	}
	p.lastNumber++
	p.currentNumbers[linkPath] = p.lastNumber
	return p.lastNumber
}

func (p *Panel) rows(live []share.ReceiveSession) []sessionRow {
	rows := make([]sessionRow, len(live), len(live)+len(p.previous))
	// Snapshots arrive newest first. Assign any unseen numbers in creation order.
	for i := len(live) - 1; i >= 0; i-- {
		rows[i] = sessionRow{ReceiveSession: live[i], number: p.sessionNumber(live[i].LinkPath)}
	}
	return append(rows, p.previous...)
}

// ServerStopped archives the final snapshot and clears state tied to the
// stopped server. Session numbers remain monotonic across restarts.
func (p *Panel) ServerStopped(final []share.ReceiveSession) {
	p.previous = p.rows(final)
	p.currentNumbers = nil
	p.form = form{}
	p.rates = rates{}
	p.focusAfterRenew = 0
}
