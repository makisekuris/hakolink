package sharing

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

type groupOperation int

const (
	createGroup groupOperation = iota
	addToGroup
	moveFiles
	renameGroup
	dissolveGroup
	removeGroup
)

type groupEdit struct {
	open         bool
	op           groupOperation
	group        history.Group
	name, target string
	issue        error
	picked       selection
	list         ui.ListState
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
		return locales.GroupNew(), locales.GroupCreate(), ""
	case addToGroup:
		return locales.GroupAddFiles(), locales.GroupConfirmAdd(), ""
	case moveFiles:
		return locales.GroupSelectTarget(), locales.GroupConfirmMove(), ""
	case renameGroup:
		return locales.GroupRename(), locales.GroupSaveName(), ""
	case dissolveGroup:
		return locales.GroupDissolveTitle(), locales.GroupConfirmDissolve(), locales.GroupDissolveWarning()
	case removeGroup:
		return locales.GroupRemoveTitle(), locales.CommonDelete(), locales.GroupRemoveWarning(len(d.picked))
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
			ui.TextInput(c.Key("name"), &d.name).Label(locales.GroupName()).Placeholder(locales.GroupName()).
				Height(36).Shrink(0).AutoFocus().OnChange(func() { d.issue = nil }).
				OnSubmit(func() {
					if strings.TrimSpace(d.name) != "" {
						v.saveGroup()
					}
				})
			disabled = strings.TrimSpace(d.name) == ""
		}
		switch d.op {
		case createGroup, addToGroup:
			v.memberPicker(c, files)
			disabled = disabled || (d.op == addToGroup && len(d.picked) == 0)
		case moveFiles:
			ui.Text(c, locales.GroupMoveFiles(len(d.picked))).FontSize(13).TextColor(t.TextMuted)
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
				}).Label(locales.GroupTarget())
			})
			disabled = d.target == ""
		case dissolveGroup, removeGroup:
			variant = components.Destructive
			components.DialogBody(c.Key("destructive-warning")).MaxHeight(160).Children(func() {
				ui.Text(c, d.group.Name).FontWeight(600).SingleLine().TruncateMiddle().Tooltip(d.group.Name)
				ui.Text(c, warning)
			})
		}
		if d.op == addToGroup || d.op == moveFiles {
			v.groupLinkNotice(c, files)
		}
		if d.issue != nil {
			issue := locales.Error(d.issue)
			ui.Text(c, issue).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13).
				MaxLines(2).TruncateMiddle().Tooltip(issue).Selectable().Shrink(0)
		}
		components.DialogActions(c, func() {
			if d.op == createGroup || d.op == addToGroup {
				ui.Text(c, locales.SelectionSelectedCount(len(d.picked))).FontSize(13).TextColor(t.TextMuted).
					Grow(1).AlignSelf(ui.Center).SingleLine().TruncateMiddle()
			}
			cancel := components.Button(c, locales.CommonCancel(), components.Outline, false).OnClick(func() { v.groupEdit = groupEdit{} })
			if d.removesGroup() {
				cancel.AutoFocus()
			}
			components.Button(c, action, variant, disabled).OnClick(v.saveGroup)
		})
	}).Width(460).Label(title)
	if d.removesGroup() {
		dialog.Role(ui.RoleAlertDialog).Description(locales.GroupDialogDescription(d.group.Name, warning))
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
			ui.Text(c, locales.GroupAddTo(d.group.Name)).FontWeight(600).SingleLine().TruncateMiddle().
				Tooltip(d.group.Name).Grow(1).MinWidth(0)
			components.Button(c, locales.FolderImport(), components.Outline, v.Server() == nil || v.picking || len(d.picked) > 0).
				OnClick(func() { v.chooseFolder(d.group) })
		})
		if len(candidates) == 0 {
			ui.Text(c, locales.GroupNoFilesToAdd()).TextColor(t.TextMuted).MaxLines(2).TruncateMiddle()
			return
		}
	} else {
		ui.Text(c, locales.GroupSelectExisting()).FontSize(13).TextColor(t.TextMuted).Shrink(0)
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
		check := ui.Checkbox(c, &checked, "").Label(locales.GroupPickFile(name)).Description(path).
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
				ui.Text(c, locales.GroupFrom(origin)).SingleLine().TruncateMiddle().MaxWidth(130).
					FontSize(12).TextColor(t.TextMuted).Tooltip(locales.GroupMoveOut(origin))
			}
		})
	}).Label(locales.GroupAvailableFiles()).Height(float32(min(4, len(candidates))*56+8)).Shrink(1).Padding(4).
		Border(1, t.Border).Radius(8)
}

func (v View) saveGroup() {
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
		d.issue = err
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
