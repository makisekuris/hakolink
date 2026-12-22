package sharing

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
)

func (v View) orderMenu(c *ui.Context) {
	const byName, manual = "按名称", "手动排序"
	label := byName
	if v.manualOrder {
		label = manual
	}
	button := components.ButtonBase(c.Key("order"), components.Outline, v.busy()).
		Label("文件排序").Description(label).Tooltip("文件排序").Padding(5, 10).Gap(6)
	button.AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).SingleLine()
		ui.Icon(c, groupChevron).Size(14, 14).Rotate(90).AccessHidden(true)
	}).PopoverMenuButton(func(m *ui.Menu) {
		order := func(name string, enabled bool) {
			current := enabled == v.manualOrder
			if !m.Item(name).Radio(current).Chosen() || current {
				return
			}
			if err := v.History.SetManualOrder(enabled); err != nil {
				v.Report("无法切换文件排序", err.Error())
				return
			}
			c.CloseToast(moveToastID)
		}
		order(byName, false)
		order(manual, true)
	}, ui.PopoverMenuButtonOptions{At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd})
}

func (v View) orderActions(c *ui.Context, m *ui.Menu, card listRow, picked selection) {
	step := func(label string, delta int) {
		i := card.index + delta
		var neighbor *history.Summary
		if i >= 0 && i < len(card.members) {
			neighbor = v.saved[card.members[i].Path]
		}
		if m.Item(label).Disabled(neighbor == nil).Chosen() {
			v.reorderFiles(c, picked, card.group, history.Insertion{Neighbor: *neighbor, After: delta > 0})
		}
	}
	step("上移一位", -1)
	step("下移一位", 1)
}

func (v View) reorderFiles(c *ui.Context, picked selection, group history.Group, at history.Insertion) {
	undo, err := v.History.ReorderFilesWithUndo(picked.files(), group, at)
	if err != nil {
		v.Report("无法调整文件顺序", err.Error())
		return
	}
	if undo != nil {
		v.offerUndo(c, undo, fmt.Sprintf("已调整 %d 个文件的顺序", len(picked)), "")
	}
}
