package sharing

import (
	"fmt"
	"maps"
	"slices"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

// Keep the version selected by the owner until the store validates the edit.
// A later frame may already show a replacement file at the same path.
type selection map[string]history.Summary

func (s selection) toggle(row *history.Summary) {
	if _, exists := s[row.File.Path]; exists {
		delete(s, row.File.Path)
	} else {
		s[row.File.Path] = *row
	}
}

func (s selection) files() []history.Summary {
	return slices.Collect(maps.Values(s))
}

func (s selection) allIn(id string) bool {
	for _, row := range s {
		if row.Membership.GroupID != id {
			return false
		}
	}
	return true
}

func (v View) groupActions(c *ui.Context, add func() ui.Element, empty bool) {
	selecting := v.selected != nil
	if !selecting {
		actions := ui.Grid(c)
		if empty {
			actions.Columns(1).GridRows(2).Gap(10)
		} else {
			actions.Columns(2).Gap(8)
		}
		actions.Children(func() {
			v.addShareButton(c, add)
			components.Button(c.Key("new-group"), "新建分组", components.Outline, v.History == nil || v.busy()).
				OnClick(func() { v.newGroup(nil) })
		})
		if len(v.saved) == 0 {
			return
		}
	}
	ui.Box(c).Grow(1)
	if selecting {
		v.selectionActions(c)
	} else {
		v.orderMenu(c)
	}
	components.SelectionButton(c.Key("select"), selecting, v.busy()).OnClick(func() {
		if selecting {
			v.selected = nil
		} else {
			v.selected = make(selection)
		}
	})
}

func (v View) addShareButton(c *ui.Context, add func() ui.Element) {
	ui.Row(c).AlignItems(ui.Stretch).Gap(1).Children(func() {
		r := c.Theme().Radius
		add().Grow(1).Radius(r, 0, 0, r)
		components.ButtonBase(c.Key("add-menu"), components.TransferAdd, v.Server() == nil || v.busy()).
			Width(30).Radius(0, r, r, 0).Label("添加共享方式").Tooltip("选择文件或从文件夹导入").
			Children(func() {
				ui.Icon(c, groupChevron).Size(14, 14).Rotate(90).AccessHidden(true)
			}).PopoverMenuButton(func(m *ui.Menu) {
			if m.Item("选择文件").Chosen() {
				v.chooseFiles()
			}
			if m.Item("从文件夹导入").Chosen() {
				v.chooseFolder(history.Group{})
			}
		}, ui.PopoverMenuButtonOptions{At: ui.AnchorBottomStart, Self: ui.AnchorTopStart})
	})
}

func (v View) selectionActions(c *ui.Context) {
	n := len(v.selected)
	state := checkState(n, len(v.saved))
	ui.CheckboxState(c.Key("all"), &state, fmt.Sprintf("已选 %d 项", n)).Label("全选文件").
		Tooltip("全选或取消全选，含折叠分组").OnChange(func() {
		v.selected = make(selection)
		if state == ui.CheckOn {
			for path, row := range v.saved {
				v.selected[path] = *row
			}
		}
	})
	components.Button(c.Key("create-from-selection"), "新建分组", components.Outline, n == 0).
		OnClick(func() { v.newGroup(maps.Clone(v.selected)) })
	components.Button(c.Key("move-selection"), "加入分组", components.Outline, !v.canMove(v.selected)).
		OnClick(func() { v.moveToGroup(v.selected) })
	components.Button(c.Key("ungroup-selection"), "移出分组", components.Outline, v.selected.allIn("")).
		OnClick(func() { v.ungroup(v.selected) })
	remove := components.Button(c.Key("remove-selection"), "删除选中", components.Outline, n == 0)
	if n > 0 {
		styleRemovalAction(c, remove, remove.Hovered() || remove.Pressed() || remove.FocusVisible())
	}
	remove.OnClick(func() { v.removeSelected() })
}

func checkState(n, total int) ui.CheckState {
	switch n {
	case 0:
		return ui.CheckOff
	case total:
		return ui.CheckOn
	default:
		return ui.CheckMixed
	}
}

func (v View) pickGroup(c *ui.Context, g history.Group, members []*share.Share) {
	n := 0
	for _, f := range members {
		if _, ok := v.selected[f.Path]; ok {
			n++
		}
	}
	state := checkState(n, len(members))
	ui.CheckboxState(c.Key("pick-group"), &state, "全选本组").Label("全选分组 " + g.Name).
		Disabled(len(members) == 0).OnChange(func() {
		for _, f := range members {
			if state == ui.CheckOn {
				v.selected[f.Path] = *v.saved[f.Path]
			} else {
				delete(v.selected, f.Path)
			}
		}
	})
}

func (v View) canMove(s selection) bool {
	for _, g := range v.groups {
		if !s.allIn(g.ID) {
			return true
		}
	}
	return false
}

func (v View) ungroup(s selection) {
	if err := v.History.MoveFiles(s.files(), ""); err != nil {
		v.Report("无法移出分组", err.Error())
		return
	}
	v.selected = nil
}

func (v View) moreMenu(c *ui.Context, name string, styleItem func(ui.Element), build func(*ui.Menu)) {
	components.ButtonBase(c.Key("more"), components.Outline, v.busy()).Size(32, 32).
		Radius(components.TransferButtonRadius).Label(name+" 的更多操作").Tooltip("更多操作").
		Children(func() { ui.Text(c, "⋯").FontSize(18).AccessHidden(true) }).
		PopoverMenuButton(build, ui.PopoverMenuButtonOptions{At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd, Item: styleItem})
}

func (v View) fileMenu(c *ui.Context, row *history.Summary, card listRow) {
	v.moreMenu(c, row.File.Name, nil, func(m *ui.Menu) {
		picked := selection{row.File.Path: *row}
		if v.manualOrder && len(card.members) > 1 {
			v.orderActions(c, m, card, picked)
			m.Separator()
		}
		grouped := row.Membership.GroupID != ""
		if v.canMove(picked) {
			label := "加入分组"
			if grouped {
				label = "移至其他分组"
			}
			if m.Item(label).Chosen() {
				v.moveToGroup(picked)
			}
		}
		if m.Item("新建分组").Chosen() {
			v.newGroup(picked)
		}
		if grouped && m.Item("移出分组").Chosen() {
			v.ungroup(picked)
		}
	})
}

func (v View) groupMenu(c *ui.Context, group history.Group, members []*share.Share, open bool) {
	// MyGo calls Item just before Content builds the label for that row.
	var row ui.Element
	v.moreMenu(c, group.Name, func(item ui.Element) { row = item }, func(m *ui.Menu) {
		server := v.Server()
		if open {
			if m.Item("预览分组链接").Chosen() {
				v.previewGroupLink(c, server.Links(share.GroupLinkPath(group)))
			}
			m.Separator()
		}
		if m.Item("加入文件").Chosen() {
			v.addMembers(group)
		}
		if m.Item("选择本机文件").Disabled(server == nil).Chosen() {
			v.choosePaths(false, group)
		}
		if m.Item("从文件夹导入").Disabled(server == nil).Chosen() {
			v.chooseFolder(group)
		}
		if m.Item("重命名分组").Chosen() {
			v.groupEdit = groupEdit{open: true, op: renameGroup, group: group, name: group.Name}
		}
		m.Separator()
		if m.Item("解散分组").Chosen() {
			v.groupEdit = groupEdit{open: true, op: dissolveGroup, group: group}
		}
		const label = "删除全部"
		remove := m.Item(label).Danger().Disabled(len(members) == 0)
		remove.Content(func(x ui.MenuItemContent) {
			if !x.Disabled {
				styleRemovalAction(x.Context, row, x.Highlighted)
			}
			ui.Text(x.Context, label).SingleLine()
		})
		if remove.Chosen() {
			picked := make(selection, len(members))
			for _, member := range members {
				picked[member.Path] = *v.saved[member.Path]
			}
			v.groupEdit = groupEdit{open: true, op: removeGroup, group: group, picked: picked}
		}
	})
}
