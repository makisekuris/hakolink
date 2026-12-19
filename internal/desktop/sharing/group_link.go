package sharing

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/networkview"
	"hakolink/internal/share"
)

func (v View) previewGroupLink(c *ui.Context, links []share.Link) {
	if len(links) == 0 {
		v.Report("无法预览分组", "分组链接已失效")
		return
	}
	primary, other := networkview.GroupLinks(links, v.Visibility)
	for _, link := range append(primary, other...) {
		if link.Network.Prefix.Addr().IsLoopback() {
			continue
		}
		c.OpenURLThen(link.URL, func(err error) {
			if err != nil {
				v.Report("无法预览分组", err.Error())
			}
		})
		return
	}
	v.Report("无法预览分组", "当前仅本机可访问，没有可用的局域网地址。")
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
	notice := "所选文件可下载时，会自动出现在分组页面上。"
	if visible > 0 {
		notice = fmt.Sprintf("加入后，持有分组链接的人将能下载其中 %d 个文件。", visible)
	}
	colors := components.ButtonColors(c.Theme(), components.Warning)
	ui.Text(c, notice).Role(ui.RoleStatus).FontSize(13).TextColor(colors.Ink).
		Background(colors.Fill).Radius(6).Padding(7, 10).Shrink(0)
}
