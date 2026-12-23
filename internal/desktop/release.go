package desktop

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/buildinfo"
	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
)

type releaseStatus struct {
	checking bool
	update   buildinfo.Update
	err      error
}

func (a *application) checkRelease() {
	window := a.window
	a.release = releaseStatus{checking: true}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		update, err := buildinfo.CheckUpdate(ctx)
		window.Update(func() {
			a.release = releaseStatus{update: update, err: err}
		})
	}()
}

var updateShield = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
	stroke-linecap="round" stroke-linejoin="round" stroke-width="2">
	<path d="M12 2 3.5 5.5v5.3c0 5 4 8.9 8.5 11.2 4.5-2.3 8.5-6.2 8.5-11.2V5.5z"/>
	<path d="M12 16V8m-3 3 3-3 3 3"/>
</svg>`))

func (a *application) releaseBadge(c *ui.Context, compact bool) {
	update := a.release.update
	action := locales.UpdateAction()
	label := locales.UpdateVersion(update.Version)
	text, tooltip := label, locales.UpdateShow(update.Version)
	variant := components.Warning
	if compact {
		text, tooltip = action, label
		variant = components.Outline
	}
	components.ButtonBase(c, variant, false).Gap(5).Padding(4, 8).MinHeight(28).
		Label(label).Tooltip(tooltip).Children(func() {
		shield := ui.Icon(c, updateShield).Size(15, 15).AccessHidden(true)
		if compact {
			shield.TextColor(c.Theme().Warning)
		}
		ui.Text(c, text).SingleLine()
	}).OnClick(func() {
		c.OpenURLThen(update.URL, func(err error) {
			if err != nil {
				a.report(locales.UpdateOpenFailed(), err.Error())
			}
		})
	})
}

func (a *application) settingsRelease(c *ui.Context) {
	t := c.Theme()
	const fontSize = 12
	const versionColumns = 15
	version := "v" + buildinfo.Version()
	versionWidth, _ := c.MeasureText(0, ui.Span{Text: strings.Repeat("0", versionColumns), Font: "monospace", Size: fontSize})
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, version).Font("monospace").FontSize(fontSize).Width(versionWidth).Shrink(0).
			SingleLine().TruncateMiddle().TextColor(t.TextMuted).Tooltip(version)
		switch {
		case a.release.checking:
			ui.Text(c, locales.UpdateChecking()).Role(ui.RoleStatus).FontSize(fontSize).TextColor(t.TextMuted)
		case a.release.err != nil:
			ui.Text(c, locales.UpdateFailed()).Role(ui.RoleStatus).FontSize(fontSize).TextColor(t.TextMuted).Tooltip(a.release.err.Error())
		case a.release.update.Version == "":
			ui.Text(c, locales.UpdateCurrent()).Role(ui.RoleStatus).FontSize(fontSize).TextColor(t.TextMuted)
		default:
			a.releaseBadge(c, false)
		}
	})
}
