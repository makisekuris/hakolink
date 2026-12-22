package sharing

import (
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
)

// A group owns its visible shells. A zero group marks the list background
// or another ungroup target and accepts only internal moves.
type groupDropArea struct {
	shell ui.Element
	group history.Group
}

type groupDropAreas []groupDropArea

func (v View) groupDropArea(shell ui.Element, group history.Group) {
	if v.drag != nil {
		v.drag.areas = append(v.drag.areas, groupDropArea{shell: shell, group: group})
	}
}

// A hit on one member highlights every visible slice, even when the header
// has scrolled away. Color changes leave the list's hit geometry intact.
func (areas groupDropAreas) highlight(t *ui.Theme, id string) {
	accent := components.ButtonColors(t, components.TransferAdd).Fill
	for _, area := range areas {
		if area.group.ID == id {
			area.shell.BorderColor(accent).Background(t.SurfaceHover.Mix(accent, .16))
		}
	}
}

// MyGo delivers a native drop to the innermost registered element. Group
// shells take priority over the panel. The rest uses ordinary import defaults.
func (v View) externalDrop(c *ui.Context, zone ui.Element, hint *string) {
	var target history.Group
	var next string
	paths := zone.DroppedFiles()
	if v.drag != nil {
		for _, area := range v.drag.areas {
			if area.group.ID == "" {
				continue
			}
			if area.shell.FileDragOver() {
				v.drag.areas.highlight(c.Theme(), area.group.ID)
				next = "＋ 添加到「" + area.group.Name + "」"
			}
			if dropped := area.shell.DroppedFiles(); len(dropped) > 0 {
				paths, target = dropped, area.group
			}
		}
	}
	if zone.FileDragOver() {
		zone.Radius(10).Background(c.Theme().SurfaceHover)
		next = "＋ 添加共享文件"
	}
	if next != *hint {
		*hint = next
		c.Invalidate()
	}
	if len(paths) > 0 {
		v.dropPaths(paths, target, c.Services().Invalidate)
	}
}
