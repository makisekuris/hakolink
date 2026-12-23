package sharing

import (
	"path/filepath"
	"strconv"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func (v View) shareFormDialog(c *ui.Context) {
	f := &v.form
	if !f.open {
		return
	}
	path := f.files[f.index]
	t := c.Theme()
	title := locales.ShareConfigureLink()
	busy := v.publication != nil
	var limits history.ShareLimits
	var valid bool
	components.FormDialog(c.Key(path), &f.open, title, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, filepath.Base(path)).Grow(1).MinWidth(0).FontWeight(600).
				SingleLine().TruncateMiddle().Tooltip(path)
			if len(f.files) > 1 {
				ui.Text(c, locales.ShareFileProgress(strconv.Itoa(f.index+1), strconv.Itoa(len(f.files)))).FontSize(13).
					TextColor(t.TextMuted).FontFeatures("tnum").Shrink(0)
			}
		})
	}, func() {
		limits, valid = shareLimitFields(c, &f.lifetimeHours, &f.maxRequests, locales.ShareLifetimeHint(), busy)

		if busy {
			ui.Text(c, locales.ShareCreatingLink()).Role(ui.RoleStatus).TextColor(t.TextMuted).FontSize(13)
		} else if f.issue != nil {
			ui.Text(c, locales.ShareUnableToShareWithError(locales.Error(f.issue))).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13).Selectable()
		}
	}, func() {
		if f.index+1 < len(f.files) {
			components.Button(c, locales.ShareSkipCurrent(), components.Secondary, busy).OnClick(v.nextShareFile)
		}
		components.Button(c, locales.ShareCancelAdding(), components.Outline, busy).OnClick(v.closeShareForm)
		components.Button(c, locales.ShareConfirmShare(), components.Primary, busy || !valid).OnClick(func() {
			server := v.Server()
			f.issue = nil
			v.publishShare(c.Services().Invalidate, func() (share.Share, error) {
				return server.ShareWithLimits(path, limits)
			})
		})
	})
	if !f.open {
		if busy {
			f.open = true // A confirmed publication still owns this dialog.
		} else {
			v.closeShareForm()
		}
	}
}

func shareLimitFields(c *ui.Context, lifetimeHours, maxRequests *string, hint string, busy bool) (history.ShareLimits, bool) {
	lifetime := components.Field(c, "hours", locales.ShareLifetimeHours(), hint, lifetimeHours, func() {
		if hours, err := parseLifetimeHours(*lifetimeHours); err == nil && hours > 24 {
			ui.Text(c, shareLifetimePreview(hours)).FontSize(13).TextColor(c.Theme().TextMuted).SingleLine().Shrink(0)
		}
	})
	lifetime.Placeholder(locales.ShareUnlimitedTime()).Disabled(busy)
	hours, hoursErr := parseLifetimeHours(*lifetimeHours)
	components.FieldError(c, lifetime, hoursErr)

	count := components.Field(c, "requests", locales.ShareDownloadCount(), "", maxRequests, nil)
	count.Placeholder(locales.ShareUnlimitedDownloads()).Disabled(busy)
	requests, requestsErr := parseMaxRequests(*maxRequests)
	components.FieldError(c, count, requestsErr)
	return history.ShareLimits{LifetimeHours: hours, MaxRequests: requests}, hoursErr == nil && requestsErr == nil
}
