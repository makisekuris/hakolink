package sharing

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func (v View) groupLinkControls(c *ui.Context, group history.Group) {
	server := v.Server()
	enabled := group.Link.Enabled
	hint := "打开后，持有链接的人可下载组内已共享的文件"
	switch {
	case server == nil:
		hint = "服务已停止"
	case enabled:
		hint = "文件列表随共享状态更新"
	case group.Link.Key != "":
		hint = "重新打开后，原链接仍然有效"
	}
	ui.Row(c).AlignItems(ui.Center).Gap(8).MinHeight(32).PaddingX(2).Children(func() {
		ui.Text(c, "分组链接").FontSize(13).FontWeight(600).SingleLine()
		components.LinkSwitch(c.Key("link"), &enabled, group.Link.Enabled && server != nil, server == nil,
			"分组链接 "+group.Name, hint).OnChange(func() {
			if _, err := server.SetGroupLink(group.ID, enabled); err != nil {
				v.Report("无法更改分组链接", err.Error())
			}
		})
		ui.Text(c, hint).FontSize(12).TextColor(c.Theme().TextMuted).SingleLine().Tooltip(hint).
			Grow(1).Basis(0).MinWidth(0).TruncateMiddle()
		if !group.Link.Enabled || server == nil {
			return
		}
		path := share.GroupLinkPath(group)
		components.Button(c.Key("preview"), "预览", components.Outline, false).
			Label("预览 " + group.Name + " 的分组链接").
			OnClick(func() { v.previewGroupLink(c, server.Links(path)) })
		components.Button(c.Key("share"), "分享链接", components.Outline, false).
			Label("分享 / 复制 " + group.Name + " 的分组链接").Tooltip("复制链接或显示二维码").
			OnClick(func() { v.ShowLinks(path, group.Name+" 的分组链接") })
	})
}

// Keep the owner's preview local even if other addresses are available.
func (v View) previewGroupLink(c *ui.Context, links []share.Link) {
	for _, link := range links {
		if !link.Network.Prefix.Addr().IsLoopback() {
			continue
		}
		c.OpenURLThen(link.URL, func(err error) {
			if err != nil {
				v.Report("无法预览分组", err.Error())
			}
		})
		return
	}
	v.Report("无法预览分组", "分组链接已失效")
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
	for _, group := range v.groups {
		if group.ID != target || !group.Link.Enabled {
			continue
		}
		visible := 0
		for _, file := range files {
			row, picked := d.picked[file.Path]
			if picked && row.Membership.GroupID != target && file.Published() {
				visible++
			}
		}
		groupVisibilityNotice(c, visible)
		return
	}
}

func groupVisibilityNotice(c *ui.Context, visible int) {
	notice := "分组链接已打开，所选文件在可下载时会出现在列表中。"
	if visible > 0 {
		notice = fmt.Sprintf("加入后，持有分组链接的人将能下载其中 %d 个文件。", visible)
	}
	colors := components.ButtonColors(c.Theme(), components.Warning)
	ui.Text(c, notice).Role(ui.RoleStatus).FontSize(13).TextColor(colors.Ink).
		Background(colors.Fill).Radius(6).Padding(7, 10).Shrink(0)
}
