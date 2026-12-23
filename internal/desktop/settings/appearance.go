package settings

import (
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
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

func LoadAppearance() mygo.ThemeSource {
	var source mygo.ThemeSource
	preferences.Get(appearanceKey, &source)
	switch source {
	case mygo.ThemeLight, mygo.ThemeDark:
		return source
	default:
		return mygo.ThemeSystem
	}
}

func (v View) chooseAppearance(source mygo.ThemeSource) {
	v.Appearance = source
	v.ApplyAppearance(source)
	v.appearanceErr = preferences.Set(appearanceKey, source)
}

func (v View) appearance(c *ui.Context) {
	ui.Column(c).Gap(6).Children(func() {
		heading(c, locales.SettingsAppearance())
		selected := v.Appearance
		if selected == "" {
			selected = mygo.ThemeSystem
		}
		ui.RadioGroup(c, func() {
			for _, option := range [...]struct {
				source mygo.ThemeSource
				label  string
				icon   *ui.SVG
			}{
				{mygo.ThemeLight, locales.SettingsLight(), sunIcon},
				{mygo.ThemeDark, locales.SettingsDark(), moonIcon},
				{mygo.ThemeSystem, locales.SettingsFollowSystem(), nil},
			} {
				variant := components.Outline
				if selected == option.source {
					variant = components.Primary
				}
				radio := ui.RadioBase(c.Key(string(option.source)), &selected, option.source)
				components.StyleButton(c, radio, variant, false).Center().Padding(5, 12).Label(option.label).
					OnChange(func() { v.chooseAppearance(option.source) }).Children(func() {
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
		}).Row().AlignSelf(ui.Start).Gap(4).Label(locales.SettingsAppearance())
		if v.appearanceErr != nil {
			ui.Text(c, locales.SettingsAppearanceSaveFailed(locales.Error(v.appearanceErr))).Role(ui.RoleAlert).
				TextColor(c.Theme().Danger).FontSize(13).Selectable()
		}
	})
}

func (v View) language(c *ui.Context) {
	languages := mygo.App.Languages()
	selected := v.ChosenLocale
	if selected != "" && !slices.Contains(languages, selected) {
		selected = ""
	}
	options := append([]string{""}, languages...)
	heading(c, locales.SettingsLanguage())
	sel := ui.SelectBase(c.Key("language"), &selected)
	label := languageLabel(selected)
	components.StyleButton(c, sel.Trigger, components.Outline, false).
		Padding(5, 10).Width(190).Shrink(0).Justify(ui.SpaceBetween).
		Label(locales.SettingsLanguage()).Value(label).Children(func() {
		ui.Text(c, label).MinWidth(0).Grow(1).SingleLine().TruncateMiddle()
		ui.Text(c, "⌄").TextColor(c.Theme().TextMuted).Shrink(0).AccessHidden(true)
	})
	sel.Popup(func(panel ui.Element) {
		t := c.Theme()
		panel.Padding(4).Gap(2).Background(t.Background).Border(1, t.Border).Radius(t.Radius)
		for _, tag := range options {
			name := languageLabel(tag)
			item := sel.Item(tag).Label(name).Padding(6, 10).Radius(t.Radius)
			if item.Highlighted() {
				item.Background(t.Accent).TextColor(t.AccentText)
			}
			item.Children(func() { ui.Text(c, name).SingleLine() })
		}
	})
	sel.Trigger.OnChange(func() { v.SetLocale(selected) })
}

func languageLabel(tag string) string {
	if tag == "" {
		return locales.SettingsFollowSystem()
	}
	return i18n.Autonym(tag)
}
