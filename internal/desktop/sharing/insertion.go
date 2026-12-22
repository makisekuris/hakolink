package sharing

import (
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
)

type dropAction uint8

const (
	noDrop dropAction = iota
	keepPosition
	changeSection
	insertAtCard
)

type dragHover struct {
	source draggedPath
	target history.Group
	action dropAction
	insert history.Insertion
}

// A section can receive any internal move. Only file cards also have an
// insertion edge. Resolve it again on release, even without a hover frame.
func (v View) dragTarget(c *ui.Context, element ui.Element, group history.Group, card *listRow) {
	d := v.drag
	over := d.accepts(ui.DragOver[draggedPath](element))
	dropped := d.accepts(ui.Drop[draggedPath](element))
	if !over && !dropped {
		return
	}
	hit := dragHover{source: d.pressed, target: group, action: keepPosition}
	if !d.picked.allIn(group.ID) {
		hit.action = changeSection
	} else if card != nil {
		if at, ok := v.cardInsertion(element, *card); ok {
			hit.action, hit.insert = insertAtCard, at
		}
	}
	if over {
		d.next = hit
		if hit.action == insertAtCard {
			insertionLine(c, element, hit.insert.After)
		}
	}
	if dropped {
		d.drop = hit
	}
}

func (v View) cardInsertion(card ui.Element, row listRow) (history.Insertion, bool) {
	_, y, _ := card.PointerPosition()
	after := y >= card.Bounds().H/2
	if !row.canInsert(v.drag.picked, after) {
		return history.Insertion{}, false
	}
	neighbor := v.saved[row.members[row.index].Path]
	return history.Insertion{Neighbor: *neighbor, After: after}, true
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
	const offset = -6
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
