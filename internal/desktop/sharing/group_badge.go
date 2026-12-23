package sharing

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func (v View) groupSharingBadge(c *ui.Context, group history.Group, members []*share.Share, enabled int, disabled bool, hint string) {
	status, variant := locales.ShareNotShared(), components.Secondary
	switch checkState(enabled, len(members)) {
	case ui.CheckOn:
		status, variant = locales.GroupAllShared(), components.Success
	case ui.CheckMixed:
		status, variant = locales.GroupPartiallyShared(), components.Warning
	}
	badge := components.ButtonBase(c, variant, disabled).Shrink(0).MinWidth(84).Padding(5, 7).Gap(4).
		Radius(components.TransferButtonRadius).
		Label(locales.GroupShareGroupLabel(group.Name)).Description(locales.GroupShareGroupDescription(status, hint)).Tooltip(hint)
	if variant == components.Secondary {
		t := c.Theme()
		badge.Border(1, t.Border).TextColor(t.TextMuted)
		if !badge.Hovered() || disabled {
			badge.Background(t.SurfacePressed)
		}
	}
	badge.Children(func() {
		ui.Text(c, status).SingleLine().FontWeight(600)
		ui.Icon(c, groupChevron).Size(12, 12).Rotate(90).AccessHidden(true)
	}).PopoverMenuButton(func(m *ui.Menu) {
		on := groupSharingAction(m, locales.GroupShareAll(), len(members)-enabled, disabled)
		off := groupSharingAction(m, locales.GroupCloseAll(), -enabled, disabled)
		enable := on.Chosen()
		if !enable && !off.Chosen() {
			return
		}

		// Snapshot only the files that need a change when the action is chosen.
		// An active link that expires during the batch keeps its old allowance.
		var targets []history.Summary
		for _, member := range members {
			if hasShareLink(*member) != enable {
				targets = append(targets, *v.saved[member.Path])
			}
		}
		v.startGroupSharing(c.Services().Invalidate, group, enable, targets)
	}, ui.PopoverMenuButtonOptions{At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd})
}

func groupSharingAction(m *ui.Menu, label string, delta int, disabled bool) *ui.MenuItem {
	item := m.Item(label)
	if disabled || delta == 0 {
		return item.Disabled(true)
	}
	sign, variant := "+", components.Success
	if delta < 0 {
		sign, variant = "−", components.Destructive
		delta = -delta
	}
	change := fmt.Sprintf("%s%d", sign, delta)
	return item.Subtitle(change).Content(func(x ui.MenuItemContent) {
		c := x.Context
		ink := components.ButtonColors(c.Theme(), variant).Ink
		if x.Highlighted {
			ink = ink.Mix(x.Text, .5)
		}
		ui.Row(c).AlignItems(ui.Baseline).Justify(ui.SpaceBetween).Gap(16).Children(func() {
			ui.Text(c, label).SingleLine().TextColor(x.Text)
			ui.Text(c, change).SingleLine().FontFeatures("tnum").FontWeight(600).TextColor(ink)
		})
	})
}
