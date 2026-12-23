package desktop

import (
	"strconv"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/buildinfo"
	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
)

var settingsGear = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none"
	stroke="currentColor" stroke-width="1.8" stroke-linejoin="round">
	<path d="M10.5 2H13.5L14 4.3 15.8 5.1 17.8 3.8 20.2 6.2 18.9 8.2 19.7 10 22 10.5
		V13.5L19.7 14 18.9 15.8 20.2 17.8 17.8 20.2 15.8 18.9 14 19.7 13.5 22
		H10.5L10 19.7 8.2 18.9 6.2 20.2 3.8 17.8 5.1 15.8 4.3 14 2 13.5
		V10.5L4.3 10 5.1 8.2 3.8 6.2 6.2 3.8 8.2 5.1 10 4.3Z"/>
	<circle cx="12" cy="12" r="3.2"/>
</svg>`))

// The first path of the lockup starts three SVG units inside its viewport.
// Put that transparent space in the margin so the painted carton lines up
// with the divider. The heading box still starts at the content edge.
func headerBrand(c *ui.Context) ui.Element {
	const width = 132
	artwork := components.BrandLockup(c.Theme())
	w, h := artwork.Size()
	scale := width / w
	var logo ui.Element
	ui.Box(c).Role(ui.RoleHeading).Label(appName).Children(func() {
		logo = ui.Image(c, artwork).Size(width, h*scale).MarginStart(-3 * scale).AccessHidden(true)
	})
	return logo
}

func (a *application) windowHeader(c *ui.Context) ui.Element {
	t := c.Theme()
	state := locales.HeaderStopped()
	var networkNote string
	if a.server != nil {
		state = locales.HeaderPort(strconv.Itoa(int(a.server.Port())))
		addresses := a.server.Addresses()
		if len(addresses) == 1 && addresses[0].Prefix.Addr().IsLoopback() {
			networkNote = locales.HeaderLocal()
		} else if a.networkIssue != nil {
			networkNote = locales.HeaderNetworkIssue()
		}
	} else if a.startErr != nil {
		state = locales.HeaderFailed()
	}

	// Native controls may occupy either side. Starting below them keeps
	// the header's margins the same in a window and in full screen.
	top := max(18, c.TitleBar().Bottom+4)
	var logo ui.Element
	ui.Column(c).Shrink(0).Padding(top, windowMargin, 0).Gap(18).DragWindow().Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			logo = headerBrand(c)
			version := "v" + buildinfo.Version()
			ui.Text(c, version).SingleLine().FontSize(13).TextColor(t.TextMuted).Tooltip(version)
			if a.release.update.Version != "" {
				a.releaseBadge(c, true)
			}
			ui.Row(c).MarginStart(ui.Auto).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, state).Shrink(0).SingleLine().FontSize(13).TextColor(t.TextMuted).Role(ui.RoleStatus)
				if networkNote != "" {
					ui.Text(c, networkNote).SingleLine().Tooltip(networkNote).FontSize(13).TextColor(t.TextMuted)
				}
				if a.startErr != nil && components.Button(c, locales.CommonRetry(), components.Outline, false).Clicked() {
					a.start(c.Services().Invalidate)
				}
				components.ButtonBase(c.Key("settings-button"), components.Outline, a.settings.Choosing).Size(36, 36).Radius(18).
					Label(locales.SettingsTitle()).Tooltip(locales.SettingsTitle()).OnClick(a.settings.Show).
					Children(func() { ui.Icon(c, settingsGear).Size(20, 20) })
			})
		})
		ui.Divider(c).Role(ui.RoleSeparator)
	})
	return logo
}
