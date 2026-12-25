package sharing

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

// Enabled files may grant access later, even if the service is stopped or
// the source is unavailable. Published files grant access immediately.
type moveImpact struct {
	changed, enabled, visible int
	opens                     bool
	closes                    int
}

func (v View) moveImpact(files []share.Share, picked selection, target string) moveImpact {
	var impact moveImpact
	// Only groups with at least one enabled member are present in the map.
	stillOpen := make(map[string]bool)
	for _, row := range picked {
		if row.Membership.GroupID == target {
			continue
		}
		impact.changed++
		if row.Link.Enabled {
			impact.enabled++
		}
	}
	for _, file := range files {
		row := v.saved[file.Path]
		if row == nil {
			continue
		}
		group := row.Membership.GroupID
		selected, ok := picked[file.Path]
		moving := ok && selected.Membership.GroupID != target
		if moving {
			if file.Published() {
				impact.visible++
			}
			if !selected.Link.Enabled && hasShareLink(file) {
				impact.enabled++
			}
		}
		if group != "" && (row.Link.Enabled || hasShareLink(file)) {
			stillOpen[group] = stillOpen[group] || !moving
		}
	}
	_, open := stillOpen[target]
	impact.opens = target != "" && !open && impact.enabled > 0
	for _, remains := range stillOpen {
		if !remains {
			impact.closes++
		}
	}
	return impact
}

func (m moveImpact) preview(target history.Group, at *history.Insertion) string {
	message := fmt.Sprintf("将 %d 个文件移至「%s」", m.changed, target.Name)
	if target.ID == "" {
		message = fmt.Sprintf("移出 %d 个文件", m.changed)
	}
	if at != nil {
		message += " · " + insertionHint(*at)
	}
	switch {
	case target.ID == "" && m.closes > 0:
		return message + fmt.Sprintf(" · %d 个原分组的链接将关闭", m.closes)
	case target.ID == "":
		return message + " · 保留单文件链接"
	case m.visible > 0:
		return message + fmt.Sprintf(" · 新增 %d 个可下载文件", m.visible)
	case m.enabled > 0:
		return message + " · 恢复共享后可下载"
	default:
		return message + " · 保持未共享"
	}
}

func (v View) dropFiles(c *ui.Context, files []share.Share, picked selection, target history.Group, at *history.Insertion) {
	impact := v.moveImpact(files, picked, target.ID)
	if impact.changed == 0 {
		return
	}
	if target.ID != "" && impact.enabled > 0 {
		v.groupEdit = groupEdit{open: true, op: confirmDrop, group: target, picked: picked, insert: at}
		return
	}
	if err := v.commitDrop(c, picked, target, at, impact); err != nil {
		v.Report("无法移动文件", err.Error())
	}
}

func (v View) commitDrop(c *ui.Context, picked selection, target history.Group, at *history.Insertion, impact moveImpact) error {
	var undo *history.MoveUndo
	var err error
	if at == nil {
		undo, err = v.History.MoveFilesWithUndo(picked.files(), target)
	} else {
		undo, err = v.History.InsertFilesWithUndo(picked.files(), target, *at)
	}
	if err != nil || undo == nil {
		return err
	}
	title := fmt.Sprintf("已将 %d 个文件移出分组", impact.changed)
	if target.ID != "" {
		title = fmt.Sprintf("已将 %d 个文件移至「%s」", impact.changed, target.Name)
	}
	var detail string
	if impact.closes > 0 {
		detail = fmt.Sprintf("%d 个原分组的链接已关闭。", impact.closes)
	}
	v.offerUndo(c, undo, title, detail)
	return nil
}

const moveToastID = "share-move"

func (v View) offerUndo(c *ui.Context, undo *history.MoveUndo, title, detail string) {
	p := v.Panel
	p.selected = nil
	c.AddToast(ui.Toast{
		ID: moveToastID, Title: title, Description: detail, Timeout: 8 * time.Second,
		Action: "撤销", OnAction: func() { p.undoRequest = undo },
	})
}

type undoPrompt struct {
	token  *history.MoveUndo
	count  int
	groups string
}

// Resolve the affected groups once when the owner requests undo. A move
// can restore files to several groups and the ungrouped list together.
func (v View) undoDrop(undo *history.MoveUndo) {
	if v.busy() || v.drawer.open || v.removal.open {
		v.Report("无法撤销移动", "请先完成当前操作。")
		return
	}
	changes := undo.Changes()
	destinations := make(map[string]bool)
	for _, change := range changes {
		if change.PreviousGroupID != "" && change.Current.Link.Enabled {
			destinations[change.PreviousGroupID] = true
		}
	}
	if len(destinations) > 0 {
		var names []string
		for _, g := range v.groups {
			if destinations[g.ID] {
				names = append(names, "「"+g.Name+"」")
			}
		}
		if len(names) != len(destinations) {
			v.Report("无法撤销移动", "原分组已不存在。")
			return
		}
		v.groupEdit = groupEdit{open: true, op: confirmUndo, undo: &undoPrompt{
			token: undo, count: len(changes), groups: strings.Join(names, "、"),
		}}
		return
	}
	if err := v.History.UndoMove(undo); err != nil {
		v.Report("无法撤销移动", err.Error())
	}
}

func (v View) dropNotice(c *ui.Context, files []share.Share) {
	d := &v.groupEdit
	var description, notice string
	if d.op == confirmDrop {
		m := v.moveImpact(files, d.picked, d.group.ID)
		description = fmt.Sprintf("将 %d 个文件移至「%s」", m.changed, d.group.Name)
		if m.opens {
			notice = "目标分组的原链接将重新可用。"
			if v.Server() == nil {
				notice = "启动服务并恢复共享后，目标分组的原链接将重新可用。"
			}
		}
		if m.visible > 0 {
			notice += fmt.Sprintf("持有分组链接的人将能下载其中 %d 个文件。", m.visible)
		}
		if m.enabled > m.visible {
			notice += fmt.Sprintf("%d 个文件将在恢复共享后出现在分组页面上。", m.enabled-m.visible)
		}
		if m.closes > 0 {
			notice += fmt.Sprintf("%d 个原分组将没有共享文件，链接随之关闭。", m.closes)
		}
	} else {
		description = fmt.Sprintf("恢复 %d 个文件原来的分组", d.undo.count)
		notice = "文件可下载时，持有" + d.undo.groups + "分组链接的人将能再次访问这些共享文件。"
	}
	ui.Text(c, description).SingleLine().TruncateMiddle().Tooltip(description).FontWeight(600)
	if d.insert != nil {
		position := insertionHint(*d.insert)
		ui.Text(c, position).SingleLine().TruncateMiddle().Tooltip(position)
	}
	colors := components.ButtonColors(c.Theme(), components.Warning)
	ui.Text(c, notice).Role(ui.RoleStatus).FontSize(13).TextColor(colors.Ink).
		Background(colors.Fill).Radius(6).Padding(7, 10).MaxLines(5).TruncateMiddle().Tooltip(notice)
	ui.Text(c, "单文件链接保持不变。已开始的下载会继续，已下载的内容无法收回。").
		FontSize(13).TextColor(c.Theme().TextMuted)
}
