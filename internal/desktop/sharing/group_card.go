package sharing

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

// A header and each of its files occupy separate virtual list rows. A large
// expanded group still builds only the cards in and near the viewport.
type listRow struct {
	group   history.Group
	file    *share.Share
	members []*share.Share // header only
	last    bool
}

func (r listRow) key() any {
	if r.file != nil {
		return r.file.Path
	}
	type headerKey string
	return headerKey(r.group.ID)
}

func (v View) listRows(files []share.Share) []listRow {
	members := make(map[string][]*share.Share, len(v.groups)+1)
	for i := range files {
		var id string
		if row := v.saved[files[i].Path]; row != nil {
			id = row.Membership.GroupID
		}
		members[id] = append(members[id], &files[i])
	}
	rows := make([]listRow, 0, len(files)+len(v.groups)+1)
	for _, g := range v.groups {
		if v.revealGroup == g.ID {
			v.list.ScrollTo(len(rows), ui.Start)
			v.revealGroup = ""
		}
		children := members[g.ID]
		showFiles := len(children) > 0 && !v.collapsed[g.ID]
		rows = append(rows, listRow{group: g, members: children, last: !showFiles})
		if showFiles {
			for i, f := range children {
				rows = append(rows, listRow{group: g, file: f, last: i == len(children)-1})
			}
		}
	}
	if len(v.groups) > 0 && len(members[""]) > 0 {
		rows = append(rows, listRow{members: members[""]})
	}
	for _, f := range members[""] {
		rows = append(rows, listRow{file: f})
	}
	return rows
}

func (v View) listRow(c *ui.Context, row listRow, first bool) {
	if len(v.groups) == 0 {
		v.file(c, *row.file)
		return
	}
	t := c.Theme()
	if row.group.ID == "" {
		ui.Column(c).PaddingTop(8).Children(func() {
			if row.file == nil {
				heading := ui.Row(c).Radius(6).Padding(6, 8)
				v.groupDropArea(heading, history.Group{})
				heading.Children(func() {
					ui.Textf(c, "未分组 · %d", len(row.members)).FontSize(13).FontWeight(600).TextColor(t.TextMuted)
				})
			} else {
				v.file(c, *row.file)
			}
		})
		return
	}

	const fileInset = 8
	shell := ui.Column(c).BorderColor(t.Border.Mix(t.TextMuted, .16)).Background(t.SurfaceHover)
	if row.file == nil {
		if !first {
			shell.MarginTop(10)
		}
		shell.Padding(8, fileInset+components.TransferCardInset, 8, 10).BorderWidth(1).Radius(12)
		if !row.last {
			shell.BorderWidth(1, 1, 0, 1).Radius(12, 12, 0, 0)
		}
	} else {
		shell.Padding(0, fileInset, 8).BorderWidth(0, 1)
		if row.last {
			shell.BorderWidth(0, 1, 1, 1).Radius(0, 0, 12, 12)
		}
	}
	v.groupDropArea(shell, row.group)
	shell.Children(func() {
		if row.file == nil {
			v.groupHeader(c, row.group, row.members)
		} else {
			v.file(c, *row.file)
		}
	})
}

var groupChevron = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m6 3.5 4.5 4.5L6 12.5"/></svg>`))

func (v View) groupHeader(c *ui.Context, g history.Group, members []*share.Share) {
	enabled, available := 0, 0
	for _, f := range members {
		if hasShareLink(*f) {
			enabled++
		}
		if f.Published() {
			available++
		}
	}
	count := fmt.Sprintf("%d/%d 已共享 · %d 个可下载", enabled, len(members), available)
	hint := "管理组内文件的共享状态"
	running := v.Server() != nil
	open := running && enabled > 0
	switch {
	case len(members) == 0:
		count, hint = "0 个文件", "加入文件后可控制共享"
	case !running:
		count, hint = fmt.Sprintf("%d 个文件 · 服务已停止", len(members)), "启动服务后可控制共享"
	case v.batch.result != nil && v.batch.group.ID == g.ID:
		count = "正在关闭共享…"
		if v.batch.enable {
			count = "正在共享文件…"
		}
		hint = count
	case !open:
		hint = "共享文件后，原分组链接可再次访问"
	}
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).AlignItems(ui.Start).Gap(2).Children(func() {
			v.groupTitle(c, g, count)
			ui.Text(c, count).Role(ui.RoleStatus).MarginLeft(22).SingleLine().TruncateMiddle().Tooltip(count).
				FontSize(12).FontFeatures("tnum").TextColor(c.Theme().TextMuted)
		})
		if v.selected != nil {
			v.pickGroup(c, g, members)
			return
		}
		components.TransferActions(c).Children(func() {
			title := g.Name + " 的分组链接"
			components.ShareButton(c.Key("share-links"), title, open, func() {
				v.ShowLinks(share.GroupLinkPath(g), title)
			})
			disabled := !running || len(members) == 0 || v.busy()
			v.groupSharingBadge(c.Key("group-sharing"), g, members, enabled, disabled, hint)
			v.groupMenu(c, g, members, open)
		})
	})
}

func (v View) groupTitle(c *ui.Context, g history.Group, count string) {
	t := c.Theme()
	open := !v.collapsed[g.ID]
	toggle := ui.ButtonBase(c.Key("fold")).Role(ui.RoleButton).Expanded(open).Label("分组 " + g.Name).
		Description(count).Tooltip(g.Name).Shrink(1).MinWidth(0).MinHeight(24).
		Justify(ui.Start).Gap(6).Radius(6).Cursor(ui.CursorPointer)
	if toggle.Hovered() {
		toggle.Background(t.SurfacePressed)
	}
	toggle.Children(func() {
		arrow := ui.Icon(c, groupChevron).Size(16, 16).TextColor(t.TextMuted).Shrink(0).AccessHidden(true)
		if open {
			arrow.Rotate(90)
		}
		ui.Text(c, g.Name).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0).FontSize(16).FontWeight(650)
	}).OnClick(func() {
		if v.collapsed == nil {
			v.collapsed = make(map[string]bool)
		}
		v.collapsed[g.ID] = open
	})
}
