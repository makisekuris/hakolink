package settings

import (
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hakolink/internal/buildinfo"
	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/share"
)

// View receives the current service state and the window's actions for one frame.
type View struct {
	*Panel
	Server                             *share.Server
	StartErr, NetworkIssue, HistoryErr error
	NotificationIssue                  string
	Start                              func(invalidate func())
	Stop                               func() error
	OpenFolder                         func(string) error
	ApplyAppearance                    func(mygo.ThemeSource)
	ChosenLocale                       string
	SetLocale                          func(string)
	Report                             func(title, detail string)
	Version                            func(*ui.Context)
}

func (v View) chooseDirectory() {
	v.Choosing = true
	v.PickDirectory(v.form.directory, func(path string, err error) {
		v.Choosing = false
		if !v.Open {
			return
		}
		if err != nil {
			v.Report(locales.SettingsChooseFolderFailed(), locales.Error(err))
		} else if path != "" {
			v.form.directory = path
		}
	})
}

func (v View) openDataDirectory() {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		v.Report(locales.SettingsDataDirectoryFailed(), locales.Error(err))
		return
	}
	if err := v.OpenFolder(dir); err != nil {
		v.Report(locales.SettingsOpenDataDirectoryFailed(), locales.Error(err))
	}
}

func (v View) Dialog(c *ui.Context) {
	t := c.Theme()
	ui.Modal(c.Key("settings"), &v.Open, func() {
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Shrink(0).Children(func() {
			const height = 26
			components.DialogTitle(c, locales.SettingsTitle()).
				Height(height).FixedLineHeight(height)
			logo := components.BrandLockup(t)
			logoWidth, logoHeight := logo.Size()
			websiteLabel := locales.SettingsWebsite()
			logoLink := ui.ButtonBase(c.Key("settings-website")).Role(ui.RoleLink).Radius(t.Radius).
				Label(websiteLabel).Tooltip(websiteLabel).Cursor(ui.CursorPointer)
			if logoLink.Hovered() {
				logoLink.Background(t.SurfaceHover)
			}
			logoLink.Children(func() {
				ui.Image(c, logo).Size(height*logoWidth/logoHeight, height).AccessHidden(true)
			}).OnClick(func() {
				c.OpenURLThen(buildinfo.WebsiteURL, func(err error) {
					if err != nil {
						v.Report(locales.SettingsOpenWebsiteFailed(), locales.Error(err))
					}
				})
			})
		})
		components.DialogBody(c.Key("settings-fields")).Children(func() {
			// Separators belong to the content column, clear of the scrollbar.
			ui.Column(c).Gap(16).Dividers(1, t.Border).Children(func() {
				v.sections(c)
			})
		})
		if v.form.issue != nil {
			issue := v.form.issue()
			ui.Text(c, issue).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13).
				MaxLines(2).Tooltip(issue).Shrink(0)
		}
		v.footer(c)
	}).Width(570).Label(locales.SettingsTitle())
	v.addressDialog(c)
}

func (v View) sections(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Wrap().GapX(30).GapY(12).Children(func() {
		v.appearance(c)
		ui.Column(c).Gap(6).Children(func() { v.language(c) })
	})
	ui.Column(c).Gap(6).Children(func() {
		heading(c, locales.SettingsPreferredPort())
		ui.Text(c, locales.SettingsPreferredPortHint()).FontSize(13).TextColor(t.TextMuted)
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.TextInput(c.Key("preferred-port"), &v.form.port).Label(locales.SettingsPreferredHTTPPort()).Width(88).Height(34)
			ui.Spacer(c)
			if v.Server != nil {
				ui.Text(c, locales.SettingsCurrentPort(strconv.Itoa(int(v.Server.Port())))).FontFeatures("tnum").TextColor(t.TextMuted)
			}
		})
	})
	ui.Column(c).Gap(6).Children(func() {
		heading(c, locales.SettingsReceiveFolder())
		ui.Text(c, locales.SettingsReceiveFolderHint()).FontSize(13).TextColor(t.TextMuted)
		ui.Row(c).AlignItems(ui.Stretch).Gap(10).Children(func() {
			dir := v.form.directory
			if dir == "" {
				dir = locales.SettingsChooseFolder()
			}
			ui.Text(c, dir).Grow(1).MinWidth(0).FontSize(14).SingleLine().TruncateMiddle().
				Padding(6, 10).Radius(t.Radius).Background(t.SurfacePressed).Selectable().Tooltip(dir)
			components.Button(c, locales.SettingsChooseFolderButton(), components.Primary, v.Choosing).OnClick(v.chooseDirectory)
		})
		if issue := v.NotificationIssue; issue != "" {
			ui.Text(c, issue).FontSize(13).TextColor(t.TextMuted).Selectable()
		}
	})
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Text(c, locales.SettingsDataDescription()).Grow(1).MinWidth(0).
			FontSize(13).TextColor(t.TextMuted)
		components.Button(c, locales.SettingsOpenDataDirectory(), components.Outline, false).OnClick(v.openDataDirectory)
	})
	v.service(c)
	if err := v.HistoryErr; err != nil {
		ui.Text(c, locales.SettingsHistorySaveFailed(locales.Error(err))).Role(ui.RoleAlert).TextColor(t.Danger).Selectable()
	}
}

func (v View) footer(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Gap(t.Space(3)).Shrink(0).Children(func() {
		ui.Divider(c).Role(ui.RoleSeparator)
		ui.Row(c).Wrap().AlignItems(ui.Center).Gap(8).Children(func() {
			v.Version(c)
			components.DialogActions(c, func() {
				components.Button(c, locales.CommonCancel(), components.Outline, false).OnClick(func() { v.Open = false })
				components.Button(c, locales.SettingsSave(), components.Primary, v.Choosing).OnClick(func() {
					if v.save() {
						v.Open = false
					}
				})
			}).MarginStart(ui.Auto)
		})
	})
}

func heading(c *ui.Context, title string) {
	ui.Text(c, title).Role(ui.RoleHeading).FontSize(c.Theme().FontSize + 1).FontWeight(600)
}
