package sharing

import (
	"maps"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

// Only an internal file gesture can supply this value. The panel keeps its
// selection snapshot even when the source card scrolls out of the list.
type draggedPath string

const fileDragThreshold = 10 // DIPs from the press, in any direction.

type dragState struct {
	pressed draggedPath
	origin  ui.Point
	active  bool
	picked  selection
	hover   dragHover
}

func (s *dragState) accepts(path draggedPath, ok bool) bool {
	return ok && s.active && s.pressed == path
}

type dragFrame struct {
	*dragState
	areas      []groupDropArea
	loose      []ui.Element
	edge       cardEdge
	surface    ui.Element
	next, drop dragHover
}

func fileDrags(zone ui.Element, enabled bool) *dragFrame {
	state := ui.Local(zone, "file-drag", func() dragState { return dragState{} })
	if !enabled {
		*state = dragState{}
		return nil
	}
	return &dragFrame{dragState: state}
}

func (v View) dragSurface(c *ui.Context, card ui.Element, row history.Summary) {
	path := row.File.Path
	if _, checked := v.selected[path]; v.selected != nil && !checked {
		return
	}
	d := v.drag
	if _, moving := d.picked[path]; d.hover.source != "" && moving {
		card.Opacity(.5)
	}
	// Keep the drag source behind the controls, never around them. MyGo
	// copies only this empty surface, leaving the preview to the panel.
	card.Children(func() {
		surface := ui.Box(c.Key("drag")).Absolute().Left(0).Top(0).Right(0).Bottom(0).ZIndex(-1).
			Cursor(ui.CursorGrab).Drag(draggedPath(path))
		if d.pressed == draggedPath(path) {
			d.surface = surface
		}
		surface.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Button != 0 {
				return false
			}
			switch ev.Kind {
			case ui.InputPointerDown:
				picked := maps.Clone(v.selected)
				if picked == nil {
					picked = selection{path: row}
				}
				*d.dragState = dragState{
					pressed: draggedPath(path), picked: picked,
					origin: ui.Point{X: ev.X, Y: ev.Y},
				}
			case ui.InputPointerMove:
				if d.active || d.pressed != draggedPath(path) {
					return false
				}
				dx, dy := ev.X-d.origin.X, ev.Y-d.origin.Y
				d.active = dx*dx+dy*dy >= fileDragThreshold*fileDragThreshold
			default:
				return false
			}
			return true
		})
	})
}

func (v View) dragToolbar(c *ui.Context, files []share.Share) {
	h := v.drag.hover
	picked := v.drag.picked
	canUngroup := !picked.allIn("")
	hint := "拖到分组上 · Esc 取消"
	if v.manualOrder {
		hint = "拖到文件上调整顺序 · Esc 取消"
	}
	switch h.action {
	case reorderSection:
		hint = "调整顺序 · " + insertionHint(h.insert)
	case keepPosition:
		if v.manualOrder {
			hint = "调整顺序 · 当前位置不变"
		} else if h.target.ID != "" {
			hint = "已在此分组中"
		}
	case changeSection:
		hint = v.moveImpact(files, picked, h.target.ID).preview(h.target, h.insertion())
	}
	dragHint(c, hint)
	if canUngroup {
		t := c.Theme()
		out := ui.Row(c.Key("ungroup-drop")).MinHeight(32).PaddingX(12).AlignItems(ui.Center).
			Border(1, t.TextMuted).Radius(t.Radius)
		v.groupDropArea(out, history.Group{})
		out.Children(func() { ui.Text(c, "移出分组").FontSize(13).FontWeight(600).SingleLine() })
	}
}

func dragHint(c *ui.Context, hint string) {
	ui.Row(c).Width(0).Grow(1).MinWidth(0).MinHeight(32).AlignItems(ui.Center).Children(func() {
		ui.Text(c, hint).SingleLine().TruncateMiddle().Tooltip(hint).Shrink(1).MinWidth(0).
			Role(ui.RoleStatus).FontSize(13).TextColor(c.Theme().TextMuted)
	})
}

func (v View) finishDragFrame(c *ui.Context, zone ui.Element, files []share.Share) {
	d := v.drag
	// MyGo delivers a drop to the innermost target. The list catches loose
	// cards, gaps and empty space outside the group shells, excluding the toolbar.
	v.groupDropArea(c.Resolve(v.list.Handle), history.Group{})

	// MyGo starts edge scrolling at 4 DIPs. Keep the list out of hit
	// testing until the file gesture activates, including between frames.
	ui.Box(c.Key("pending-file-press")).Absolute().Fill().AccessHidden(true).
		HitTest(func(_, _ float32, _ ui.Rect) bool { return d.pressed != "" && !d.active })
	if d.accepts(ui.DragOver[draggedPath](zone)) {
		d.next.source = d.pressed
	}
	for _, area := range d.areas {
		v.dragTarget(c, area.shell, area.group)
	}
	next, drop := d.next, d.drop
	if next.action == changeSection {
		d.highlight(c.Theme(), next.target.ID, next.insertion() != nil)
	}
	// The card tracks the drag over other parts of the window. Once it
	// scrolls out of the virtual list, the panel still receives DragOver.
	dragging := d.active && d.surface.Dragging()
	if dragging {
		d.surface.Cursor(ui.CursorGrabbing)
	}
	if dragging || next.source != "" {
		dragPreview(c, zone, d.picked[string(d.pressed)].File.Name, len(d.picked))
	}
	// The toolbar precedes the list in build order. Refresh its preview
	// on transitions. Only the actual release target can commit a move.
	if d.hover != next {
		d.hover = next
		c.Invalidate()
	}
	switch drop.action {
	case reorderSection:
		v.reorderFiles(c, d.picked, drop.target, drop.insert)
	case changeSection:
		v.dropFiles(c, files, d.picked, drop.target, drop.insertion())
	}
	if _, held := d.surface.PressedButton(); !held && next.source == "" {
		*d.dragState = dragState{}
	}
}
