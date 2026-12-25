package sharing

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

type groupOperation int

const (
	createGroup groupOperation = iota
	addToGroup
	moveFiles
	confirmDrop
	confirmUndo
	renameGroup
	dissolveGroup
	removeGroup
)

type groupEdit struct {
	open                bool
	op                  groupOperation
	group               history.Group
	name, target, issue string
	picked              selection
	insert              *history.Insertion
	undo                *undoPrompt
	list                ui.ListState
}

func (v View) newGroup(picked selection) {
	if picked == nil {
		picked = make(selection)
	}
	v.groupEdit = groupEdit{open: true, op: createGroup, picked: picked}
}

func (v View) addMembers(group history.Group) {
	v.groupEdit = groupEdit{open: true, op: addToGroup, group: group, picked: make(selection)}
}

func (v View) moveToGroup(picked selection) {
	v.groupEdit = groupEdit{open: true, op: moveFiles, picked: picked}
}

func (d *groupEdit) removesGroup() bool {
	return d.op == dissolveGroup || d.op == removeGroup
}

func (d *groupEdit) labels() (title, action, warning string) {
	switch d.op {
	case createGroup:
		return "新建分组", "创建分组", ""
	case addToGroup:
		return "加入文件", "确认加入", ""
	case moveFiles:
		return "选择目标分组", "确认移动", ""
	case confirmDrop:
		return "移动共享文件？", "确认移动", ""
	case confirmUndo:
		return "撤销移动？", "确认撤销", ""
	case renameGroup:
		return "重命名分组", "保存名称", ""
	case dissolveGroup:
		return "解散分组？", "确认解散",
			"分组链接将永久失效。所有文件将回到未分组，单文件链接和下载记录都会保留。"
	case removeGroup:
		return "删除分组和全部共享记录？", "确认删除",
			fmt.Sprintf("将从共享列表移除组内 %d 个文件并清除下载记录。分组链接和单文件链接都将失效。本机原文件会保留。", len(d.picked))
	default:
		panic("unknown group operation")
	}
}

func (v View) groupDialog(c *ui.Context, files []share.Share) {
	d := &v.groupEdit
	if !d.open {
		return
	}
	title, action, warning := d.labels()
	t := c.Theme()
	dialog := ui.Modal(c.Key("group-dialog"), &d.open, func() {
		components.DialogTitle(c, title)
		disabled := false
		variant := components.Primary
		if d.op == createGroup || d.op == renameGroup {
			ui.TextInput(c.Key("name"), &d.name).Label("分组名称").Placeholder("分组名称").
				Height(36).Shrink(0).AutoFocus().OnChange(func() { d.issue = "" }).
				OnSubmit(func() {
					if strings.TrimSpace(d.name) != "" {
						v.saveGroup(c, files)
					}
				})
			disabled = strings.TrimSpace(d.name) == ""
		}
		switch d.op {
		case createGroup, addToGroup:
			v.memberPicker(c, files)
			disabled = disabled || (d.op == addToGroup && len(d.picked) == 0)
		case moveFiles:
			ui.Textf(c, "将选中的 %d 个文件移至", len(d.picked)).FontSize(13).TextColor(t.TextMuted)
			components.DialogBody(c).MaxHeight(240).Children(func() {
				ui.RadioGroup(c, func() {
					for _, g := range v.groups {
						if d.picked.allIn(g.ID) {
							continue
						}
						ui.Radio(c.Key(g.ID), &d.target, g.ID, "").Label(g.Name).Tooltip(g.Name).
							Padding(8).Radius(6).Children(func() {
							ui.Text(c, g.Name).SingleLine().TruncateMiddle().Shrink(1)
						})
					}
				}).Label("目标分组")
			})
			disabled = d.target == ""
		case confirmDrop, confirmUndo:
			v.dropNotice(c, files)
		case dissolveGroup, removeGroup:
			variant = components.Destructive
			ui.Text(c, d.group.Name).FontWeight(600).SingleLine().TruncateMiddle().Tooltip(d.group.Name)
			ui.Text(c, warning)
		}
		if d.op == addToGroup || d.op == moveFiles {
			v.groupLinkNotice(c, files)
		}
		if d.issue != "" {
			ui.Text(c, d.issue).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13).
				MaxLines(2).TruncateMiddle().Tooltip(d.issue).Selectable().Shrink(0)
		}
		components.DialogActions(c, func() {
			if d.op == createGroup || d.op == addToGroup {
				ui.Textf(c, "已选 %d 项", len(d.picked)).FontSize(13).TextColor(t.TextMuted).Grow(1).AlignSelf(ui.Center)
			}
			cancel := components.Button(c, "取消", components.Outline, false).OnClick(func() { v.groupEdit = groupEdit{} })
			if d.removesGroup() || d.op == confirmDrop || d.op == confirmUndo {
				cancel.AutoFocus()
			}
			components.Button(c, action, variant, disabled).OnClick(func() { v.saveGroup(c, files) })
		})
	}).Width(460).Label(title)
	if d.removesGroup() {
		dialog.Role(ui.RoleAlertDialog).Description(d.group.Name + "。" + warning)
	}
	if !d.open {
		v.groupEdit = groupEdit{}
	}
}

func (v View) memberPicker(c *ui.Context, files []share.Share) {
	d := &v.groupEdit
	candidates := make([]*history.Summary, 0, len(files))
	for _, f := range files {
		row := v.saved[f.Path]
		if row != nil && (d.op == createGroup || row.Membership.GroupID != d.group.ID) {
			candidates = append(candidates, row)
		}
	}
	t := c.Theme()
	if d.op == addToGroup {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "加入到「"+d.group.Name+"」").FontWeight(600).SingleLine().TruncateMiddle().
				Tooltip(d.group.Name).Grow(1).MinWidth(0)
			components.Button(c, "从文件夹导入", components.Outline, v.Server() == nil || v.picking || len(d.picked) > 0).
				OnClick(func() { v.chooseFolder(d.group) })
		})
		if len(candidates) == 0 {
			ui.Text(c, "列表中暂无可加入的文件。").TextColor(t.TextMuted)
			return
		}
	} else {
		ui.Text(c, "选择已有文件（可选）").FontSize(13).TextColor(t.TextMuted).Shrink(0)
		if len(candidates) == 0 {
			return
		}
	}
	groupNames := make(map[string]string, len(v.groups))
	for _, g := range v.groups {
		groupNames[g.ID] = g.Name
	}
	d.list.Key = func(i int) any { return candidates[i].File.Path }
	ui.List(c.Key("candidates"), &d.list, len(candidates), func(i int) {
		row := candidates[i]
		path, name := row.File.Path, row.File.Name
		_, checked := d.picked[path]
		check := ui.Checkbox(c, &checked, "").Label("选取 "+name).Description(path).
			AlignItems(ui.Center).Padding(7, 8).Radius(6).Tooltip(path).
			OnChange(func() { d.picked.toggle(row) })
		if check.Hovered() || checked {
			check.Background(t.SurfaceHover)
		}
		check.Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
				ui.Text(c, name).SingleLine().TruncateMiddle().FontWeight(550)
				ui.Text(c, path).SingleLine().TruncateMiddle().TextColor(t.TextMuted).FontSize(12)
			})
			if origin := groupNames[row.Membership.GroupID]; origin != "" {
				ui.Text(c, fmt.Sprintf("来自 %s", origin)).SingleLine().TruncateMiddle().MaxWidth(130).
					FontSize(12).TextColor(t.TextMuted).Tooltip("将从「" + origin + "」移出")
			}
		})
	}).Label("可选文件").Height(float32(min(4, len(candidates))*56+8)).Shrink(1).Padding(4).
		Border(1, t.Border).Radius(8)
}

func (v View) saveGroup(c *ui.Context, files []share.Share) {
	d := &v.groupEdit
	var err error
	target := d.group
	switch d.op {
	case createGroup:
		target, err = v.History.CreateGroup(d.name, d.picked.files())
	case renameGroup:
		err = v.History.RenameGroup(target.ID, d.name)
	case addToGroup:
		err = v.History.MoveFiles(d.picked.files(), target.ID)
	case moveFiles:
		target.ID = d.target
		err = v.History.MoveFiles(d.picked.files(), target.ID)
	case confirmDrop:
		err = v.commitDrop(c, d.picked, target, d.insert, v.moveImpact(files, d.picked, target.ID))
	case confirmUndo:
		err = v.History.UndoMove(d.undo.token)
	case dissolveGroup:
		err = v.History.DissolveGroup(target.ID)
	case removeGroup:
		members := d.picked.files()
		if server := v.Server(); server != nil {
			err = server.RemoveGroup(target, members)
		} else {
			err = v.History.RemoveGroup(target, members)
		}
	}
	if err != nil {
		d.issue = err.Error()
		return
	}
	if d.op == confirmDrop || d.op == confirmUndo {
		v.groupEdit = groupEdit{}
		return
	}
	if d.op != renameGroup {
		delete(v.collapsed, target.ID)
	}
	if !d.removesGroup() {
		v.revealGroup = target.ID
	}
	v.selected = nil
	v.groupEdit = groupEdit{}
}
