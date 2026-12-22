package sharing

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
)

var dragDocument = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
	stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
	<path d="M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9zM14 3v6h6M8 13h8M8 17h5"/>
</svg>`))

func dragPreview(c *ui.Context, zone ui.Element, name string, count int) {
	const (
		inset   = 8
		offset  = 14
		height  = 40
		padding = 12
		icon    = 18
		gap     = 8
	)
	label := name
	if count > 1 {
		label = fmt.Sprintf("%d 个文件", count)
	}
	x, y, _ := zone.PointerPosition()
	x, y = zone.LocalToWindow(x, y)
	w, h := c.Size()
	if x < 0 || y < 0 || x >= w || y >= h {
		return
	}
	tw, _ := c.MeasureText(0, ui.Span{Text: label, Size: 14, Weight: 600})
	width := min(260, w-2*inset, tw+2*(padding+1)+icon+gap)
	x = max(inset, min(x+offset, w-width-inset))
	if y+offset+height+inset > h {
		y = max(inset, y-offset-height)
	} else {
		y += offset
	}

	t := c.Theme()
	accent := components.ButtonColors(t, components.TransferAdd).Fill
	ui.Overlay(c, func() {
		card := ui.Row(c.Key("file-drag-preview")).Absolute().Left(x).Top(y).Size(width, height).
			IgnoreInput(true).AccessHidden(true).AlignItems(ui.Center).Gap(gap).PaddingX(padding).
			Radius(10).Background(components.CardBackground(t)).Border(1, t.Border.Mix(accent, .55)).
			Shadow(0, 4, 12, 0, ui.RGB(0, 0, 0).Alpha(.18))
		// Animate the lift only. Interpolating Left or Top lags behind the pointer.
		if !c.Preferences().ReduceMotion {
			card.Transition(ui.ElementTransition{
				Duration: 120 * time.Millisecond, Shadows: true,
				Enter: &ui.Motion{Scale: .94, Y: 3, Opacity: .8},
			})
		}
		card.Children(func() {
			ui.Icon(c, dragDocument).Size(icon, icon).Shrink(0).TextColor(accent)
			ui.Text(c, label).SingleLine().FontSize(14).FontWeight(600).TruncateMiddle().Shrink(1).MinWidth(0)
		})
	})
}
