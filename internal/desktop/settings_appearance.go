package desktop

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"
)

const appearanceKey = "appearance"

var sunIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
	stroke-width="1.8" stroke-linecap="round">
	<circle cx="12" cy="12" r="4"/>
	<path d="M12 2v2m0 16v2M4.93 4.93l1.42 1.42m11.3 11.3 1.42 1.42M2 12h2m16 0h2M4.93 19.07l1.42-1.42m11.3-11.3 1.42-1.42"/>
</svg>`))

var moonIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
	stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
	<path d="M20.8 15.2A9 9 0 0 1 8.8 3.2a9 9 0 1 0 12 12Z"/>
</svg>`))

func loadAppearance() mygo.ThemeSource {
	var source mygo.ThemeSource
	preferences.Get(appearanceKey, &source)
	switch source {
	case mygo.ThemeLight, mygo.ThemeDark:
		return source
	default:
		return mygo.ThemeSystem
	}
}

func (a *application) chooseAppearance(source mygo.ThemeSource) {
	a.appearance = source
	if a.window != nil {
		mygo.Theme.SetSource(source)
		a.updateAppIcon()
	}
	a.appearanceErr = preferences.Set(appearanceKey, source)
}

func (a *application) appearanceSettings(c *ui.Context) {
	ui.Column(c).Gap(6).Children(func() {
		settingsHeading(c, "外观")
		selected := a.appearance
		if selected == "" {
			selected = mygo.ThemeSystem
		}
		ui.RadioGroup(c, func() {
			for _, option := range [...]struct {
				source mygo.ThemeSource
				label  string
				icon   *ui.SVG
			}{
				{mygo.ThemeLight, "浅色", sunIcon},
				{mygo.ThemeDark, "深色", moonIcon},
				{mygo.ThemeSystem, "跟随系统", nil},
			} {
				variant := buttonOutline
				if selected == option.source {
					variant = buttonPrimary
				}
				radio := ui.RadioBase(c.Key(string(option.source)), &selected, option.source)
				styleDesktopButton(c, radio, variant, false).Center().Padding(5, 12).Label(option.label).
					OnChange(func() { a.chooseAppearance(option.source) }).Children(func() {
					if option.icon != nil {
						ui.Icon(c, option.icon).Size(18, 18)
					} else {
						ui.Text(c, option.label).SingleLine()
					}
				})
				if option.icon != nil {
					radio.Tooltip(option.label)
				}
			}
		}).Row().AlignSelf(ui.Start).Gap(4).Label("外观")
		if a.appearanceErr != nil {
			ui.Text(c, "无法保存外观设置："+a.appearanceErr.Error()).Role(ui.RoleAlert).
				TextColor(c.Theme().Danger).FontSize(13).Selectable()
		}
	})
}
