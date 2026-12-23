package sharing

import (
	"errors"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

type groupBatch struct {
	group    history.Group
	enable   bool
	result   <-chan []share.GroupSharingResult
	open     bool
	changed  int
	failures []share.GroupSharingResult
}

// The worker owns only this snapshot and its buffered result. Stopping the
// service detaches the channel so a late result cannot affect a new session.
func (v View) startGroupSharing(invalidate func(), group history.Group, enable bool, members []history.Summary) {
	server := v.Server()
	if server == nil || v.batch.result != nil || len(members) == 0 {
		return
	}
	done := make(chan []share.GroupSharingResult, 1)
	v.batch = groupBatch{group: group, enable: enable, result: done}
	go func() {
		done <- server.SetGroupSharing(group.ID, enable, members)
		invalidate()
	}()
}

func (p *Panel) finishGroupSharing() {
	b := &p.batch
	select {
	case results := <-b.result:
		b.result = nil
		for _, r := range results {
			if r.Err != nil {
				b.failures = append(b.failures, r)
			} else if r.Changed {
				b.changed++
			}
		}
		if len(b.failures) == 0 {
			p.batch = groupBatch{}
			return
		}
		b.open = true
	default:
	}
}

func (v View) groupFailureDialog(c *ui.Context) {
	b := &v.batch
	if !b.open {
		return
	}
	action := "close"
	if b.enable {
		action = "share"
	}
	title := locales.GroupPartialActionFailure(action)
	if b.changed == 0 {
		title = locales.GroupActionFailure(action)
	}
	ui.Modal(c.Key("group-failures"), &b.open, func() {
		components.DialogTitle(c, title)
		ui.Text(c, b.group.Name).FontWeight(600).SingleLine().TruncateMiddle().Tooltip(b.group.Name)
		ui.Text(c, locales.GroupBatchResult(b.changed, action, len(b.failures))).Role(ui.RoleStatus).
			MaxLines(2).TruncateMiddle()
		var retry []history.Summary
		components.DialogBody(c).MaxHeight(240).Children(func() {
			for _, failure := range b.failures {
				f := failure.Member.File
				if !errors.Is(failure.Err, history.ErrGroupMemberChanged) {
					retry = append(retry, failure.Member)
				}
				ui.Column(c.Key(f.Path)).Gap(3).Children(func() {
					ui.Text(c, f.Name).SingleLine().TruncateMiddle().FontWeight(600).Tooltip(f.Path)
					text := locales.Error(failure.Err)
					ui.Text(c, text).FontSize(13).TextColor(c.Theme().Danger).MaxLines(3).
						TruncateMiddle().Tooltip(text).Selectable()
				})
			}
		})
		components.DialogActions(c, func() {
			components.Button(c, locales.CommonClose(), components.Outline, false).AutoFocus().OnClick(func() { v.batch = groupBatch{} })
			if len(retry) > 0 {
				components.Button(c, locales.GroupRetryFailures(), components.Primary, v.Server() == nil).OnClick(func() {
					v.startGroupSharing(c.Services().Invalidate, b.group, b.enable, retry)
				})
			}
		})
	}).Width(460).Role(ui.RoleAlertDialog).Label(title)
	if !b.open {
		v.batch = groupBatch{}
	}
}
