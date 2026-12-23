package sharing

import (
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/networkview"
	"hakolink/internal/share"
)

func (v View) previewGroupLink(c *ui.Context, links []share.Link) {
	if len(links) == 0 {
		v.Report(locales.GroupPreviewFailed(), locales.GroupLinkExpired())
		return
	}
	primary, other := networkview.GroupLinks(links, v.Visibility)
	for _, link := range append(primary, other...) {
		if link.Network.Prefix.Addr().IsLoopback() {
			continue
		}
		c.OpenURLThen(link.URL, func(err error) {
			if err != nil {
				v.Report(locales.GroupPreviewFailed(), locales.Error(err))
			}
		})
		return
	}
	v.Report(locales.GroupPreviewFailed(), locales.GroupNoLANAddress())
}

// Show the effect of the pending move in the existing dialog. Files already
// in the destination do not gain access a second time.
func (v View) groupLinkNotice(c *ui.Context, files []share.Share) {
	d := &v.groupEdit
	target := d.target
	if d.op == addToGroup {
		target = d.group.ID
	}
	if target == "" || len(d.picked) == 0 {
		return
	}
	visible := 0
	for _, file := range files {
		row, picked := d.picked[file.Path]
		if picked && row.Membership.GroupID != target && file.Published() {
			visible++
		}
	}
	groupVisibilityNotice(c, visible)
}

func groupVisibilityNotice(c *ui.Context, visible int) {
	notice := locales.GroupLinkPending()
	if visible > 0 {
		notice = locales.GroupLinkAccess(visible)
	}
	colors := components.ButtonColors(c.Theme(), components.Warning)
	ui.Text(c, notice).Role(ui.RoleStatus).FontSize(13).TextColor(colors.Ink).MaxLines(2).
		TruncateMiddle().Tooltip(notice).Background(colors.Fill).Radius(6).Padding(7, 10).Shrink(0)
}
