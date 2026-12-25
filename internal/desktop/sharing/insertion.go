package sharing

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
)

type dropAction uint8

const (
	noDrop dropAction = iota
	keepPosition
	changeSection
	reorderSection
)

type dragHover struct {
	source draggedPath
	target history.Group
	action dropAction
	insert history.Insertion // Zero for a section drop without a card edge.
}

// Compare hovers by value between frames. A pending move may keep its
// insertion after the pointer and the list have both moved on.
func (h *dragHover) insertion() *history.Insertion {
	if h.insert.Neighbor.File.Path == "" {
		return nil
	}
	return &h.insert
}

func insertionHint(at history.Insertion) string {
	side := "前面"
	if at.After {
		side = "后面"
	}
	return fmt.Sprintf("放在「%s」%s", at.Neighbor.File.Name, side)
}

// Only the current frame owns the element. Preserve the saved neighbor,
// never the element or a virtual row index, through access confirmation.
type cardEdge struct {
	card    ui.Element
	at      history.Insertion
	allowed bool
}

// A line occupies the space between cards. Keep that space droppable,
// preferring an unselected neighbor when both cards touch the same gap.
func (v View) cardInsertion(card ui.Element, row listRow) {
	x, y, _ := card.PointerPosition()
	b := card.Bounds()
	if x < 0 || x >= b.W || y < -components.TransferCardGap || y >= b.H+components.TransferCardGap {
		return
	}
	if (y < 0 || y >= b.H) && v.drag.edge.allowed {
		return
	}
	after := y >= b.H/2
	neighbor := v.saved[row.members[row.index].Path]
	v.drag.edge = cardEdge{
		card:    card,
		at:      history.Insertion{Neighbor: *neighbor, After: after},
		allowed: row.canInsert(v.drag.picked, after),
	}
}

// Let MyGo resolve the section first. Only the list and group shells can
// use a card edge. A toolbar drop must ignore rows scrolled underneath it.
func (v View) dragTarget(c *ui.Context, element ui.Element, group history.Group) {
	d := v.drag
	over := d.accepts(ui.DragOver[draggedPath](element))
	dropped := d.accepts(ui.Drop[draggedPath](element))
	if !over && !dropped {
		return
	}
	hit := dragHover{source: d.pressed, target: group, action: keepPosition}
	edge := &d.edge
	atCard := edge.card.Valid() && edge.at.Neighbor.Membership.GroupID == group.ID &&
		(group.ID != "" || element.ID() == c.Resolve(v.list.Handle).ID())
	// A selected card consumes the drop even for mixed selections. Never
	// turn a blocked edge into an append to the containing section.
	if !atCard || edge.allowed {
		if atCard {
			hit.insert = edge.at
		}
		if !d.picked.allIn(group.ID) {
			hit.action = changeSection
		} else if atCard {
			hit.action = reorderSection
		}
	}
	if over {
		d.next = hit
		if hit.insertion() != nil {
			insertionLine(c, edge.card, hit.insert.After)
		}
	}
	if dropped {
		d.drop = hit
	}
}

// The order is unchanged if the picked block already sits against this
// edge. Check the entire section, including rows outside the viewport.
func (r listRow) canInsert(picked selection, after bool) bool {
	if _, selected := picked[r.members[r.index].Path]; selected {
		return false
	}
	start := r.index - len(picked)
	if after {
		start = r.index + 1
	}
	if start < 0 || start+len(picked) > len(r.members) {
		return true
	}
	for _, file := range r.members[start : start+len(picked)] {
		if _, selected := picked[file.Path]; !selected {
			return true
		}
	}
	return false
}

// Paint inside the list's clip and outside the card's layout. Anchoring
// the line to the card also keeps it aligned during edge scrolling.
func insertionLine(c *ui.Context, card ui.Element, after bool) {
	// Center a two-DIP line in the eight-DIP gap beyond the card border.
	const offset = -components.TransferCardGap/2 - 2
	accent := components.ButtonColors(c.Theme(), components.TransferAdd).Fill
	card.Children(func() {
		line := ui.Box(c.Key("insertion-line")).Absolute().Left(3).Right(3).Height(2).
			Background(accent).Radius(1).IgnoreInput(true).AccessHidden(true)
		if after {
			line.Bottom(offset)
		} else {
			line.Top(offset)
		}
		line.Children(func() {
			ui.Box(c).Absolute().Left(-2).Top(-2).Size(6, 6).Radius(3).Background(accent)
		})
	})
}
