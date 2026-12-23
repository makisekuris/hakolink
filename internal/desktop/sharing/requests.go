package sharing

import (
	"strconv"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func fileRequestStatus(c *ui.Context, file share.Share) {
	t := c.Theme()
	status := ""
	color := t.TextMuted
	switch {
	case len(file.Active) > 0:
		status, color = locales.ShareRequesting(), t.Accent
	case file.HasRequests:
		status = locales.ShareRequested()
	default:
		return
	}
	ui.Text(c, status).Role(ui.RoleStatus).TextColor(color).FontWeight(600).Shrink(0)
}

func fileRestrictionTags(c *ui.Context, file share.Share) {
	limits := file.Limits
	if limits.MaxRequests > 0 {
		remaining := limits.MaxRequests - file.UsedRequests
		remainingText := strconv.FormatUint(remaining, 10)
		limitText := strconv.FormatUint(limits.MaxRequests, 10)
		components.SummaryTag(c, locales.ShareRemainingTag(remainingText, limitText),
			locales.ShareRemainingTooltip(limitText, remainingText))
	}
	if limits.LifetimeHours > 0 {
		hoursText := strconv.FormatInt(limits.LifetimeHours, 10)
		components.SummaryTag(c, locales.ShareLifetimeTag(hoursText), locales.ShareLifetimeTooltip(int(limits.LifetimeHours)))
	}
}

func requestStatus(status history.Status) string {
	switch status {
	case history.Completed:
		return locales.ShareCompleted()
	case history.Interrupted:
		return locales.ShareInterrupted()
	case history.Stopped:
		return locales.ShareServiceStopped()
	case history.SourceModified:
		return locales.ShareSourceModified()
	}
	return string(status)
}
