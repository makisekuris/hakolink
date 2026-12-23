package sharing

import (
	"path/filepath"
	"slices"
	"strconv"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/history"
	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

type drawerState struct {
	path string
	open bool
	tab  int
	list ui.ListState
}

// MyGo Tabs uses three theme spacing units on either side of each label.
const drawerTextSpacing = 3

func drawerCard(c *ui.Context, verticalPadding float32) ui.Element {
	t := c.Theme()
	const border = 1
	return ui.Column(c).Padding(verticalPadding, t.Space(drawerTextSpacing)-border).
		Radius(10).Background(t.Surface).Border(border, t.Border)
}

func (v View) fileDrawer(c *ui.Context, files []share.Share) {
	p := v.Panel
	width, _ := c.Size()
	mobile.Drawer(c, &p.drawer.open, mobile.DrawerOptions{End: true, Width: min(500, width*.86)}, func() {
		i := slices.IndexFunc(files, func(f share.Share) bool { return f.Path == p.drawer.path })
		if i < 0 {
			p.drawer.open = false
			return
		}
		file := files[i]
		body := ui.Column(c.Key(file.Path)).Fill().Padding(20).Gap(14)
		// MyGo 0.11.1 sets the slide target after laying out its draggable
		// panel. Request the frame that applies that target on an idle window.
		bounds := body.Bounds()
		if bounds.W > 0 && ((p.drawer.open && bounds.X >= width-.5) || (!p.drawer.open && bounds.X < width-.5)) {
			c.AnimationFrame()
		}
		body.Children(func() {
			v.drawerHeader(c, file)
			ui.Tabs(c, &p.drawer.tab, locales.ShareConnectionsTab(), locales.ShareDetailsTab()).Label(locales.ShareDetailsTabsLabel())
			if p.drawer.tab == 0 {
				var downloads []history.Download
				if v.History != nil {
					downloads = v.History.Downloads(file.Path)
				}
				p.connections(c, file, downloads)
			} else {
				v.fileInformation(c, file)
			}
		})
	})
}

func (v View) drawerHeader(c *ui.Context, file share.Share) {
	t := c.Theme()
	ui.Column(c).MarginStart(t.Space(drawerTextSpacing)).Gap(2).Shrink(0).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
			ui.Column(c).Role(ui.RoleHeading).Label(file.Name).MinWidth(0).Shrink(1).Children(func() {
				title := ui.ButtonBase(c).Label(locales.ShareCopyFileNameLabel(file.Name)).
					Tooltip(locales.ShareCopyFileNameTooltip(file.Name)).
					Justify(ui.Start).MinWidth(0).Cursor(ui.CursorPointer)
				title.Children(func() {
					name := ui.Text(c, file.Name).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0).
						FontSize(20).FontWeight(650)
					if title.Hovered() {
						name.Underline()
					}
				}).OnClick(func() { v.CopyText(c, locales.ShareFileName(), file.Name) })
			})
			components.CloseButton(c, locales.ShareCloseFileDetails()).AutoFocus().OnClick(func() { v.drawer.open = false })
		})
		dir := filepath.Dir(file.Path)
		folder := ui.ButtonBase(c).AlignSelf(ui.Start).Gap(5).Label(locales.ShareOpenFilePath()).Description(dir).
			Tooltip(dir).Cursor(ui.CursorPointer)
		folder.Children(func() {
			text := ui.Text(c, locales.ShareOpenFilePath()).FontSize(13).TextColor(t.TextMuted).Underline()
			if folder.Hovered() {
				text.TextColor(t.Accent)
			}
			components.FolderOpenIcon(c)
		}).OnClick(func() {
			if err := v.OpenFolder(dir); err != nil {
				v.Report(locales.ShareCannotOpenFolder(), locales.Error(err))
			}
		})
	})
}

func sharingState(file share.Share) string {
	switch {
	case file.Revoked:
		return locales.ShareRevoked()
	case file.ID == "":
		return locales.ShareNotShared()
	case file.Source.Kind == share.SourceWaiting:
		return locales.ShareWaitingRestore()
	case !file.Published():
		return locales.SharePaused()
	default:
		return locales.ShareSharing()
	}
}

func (v View) fileInformation(c *ui.Context, file share.Share) {
	t := c.Theme()
	created := locales.ShareCreationTimeUnavailable()
	if !file.CreatedAt.IsZero() {
		created = locales.LocalDateTime(file.CreatedAt)
	}
	fields := [...]struct {
		label, value string
		copyable     bool
	}{
		{locales.ShareFileName(), file.Name, true},
		{locales.SharePath(), file.Path, true},
		{locales.ShareFileSize(), locales.ShareFileSizeValue(transferfmt.ByteSize(uint64(file.Size)), strconv.FormatInt(file.Size, 10)), false},
		{locales.ShareCreationTime(), created, false},
		{locales.ShareModifiedTime(), locales.LocalDateTime(file.ModifiedAt), false},
		{locales.ShareLastSharedTime(), locales.LocalDateTime(file.SharedAt), false},
		{locales.ShareSharingStatus(), sharingState(file), false},
	}
	ui.Scroll(c.Key("metadata")).Grow(1).Label(locales.ShareFileProperties()).Children(func() {
		drawerCard(c, 15).Gap(13).Children(func() {
			for _, field := range fields {
				ui.Column(c).Gap(3).Children(func() {
					ui.Text(c, field.label).FontSize(12).TextColor(t.TextMuted)
					if !field.copyable {
						ui.Text(c, field.value).Selectable()
						return
					}
					action := locales.ShareCopyField(field.label)
					button := ui.ButtonBase(c).Column().AlignSelf(ui.Start).AlignItems(ui.Stretch).MaxWidthPercent(100).
						Label(action).Description(field.value).Tooltip(action).Cursor(ui.CursorPointer)
					button.Children(func() {
						text := ui.Text(c, field.value)
						if button.Hovered() {
							text.Underline()
						}
					}).OnClick(func() { v.CopyText(c, field.label, field.value) })
				})
			}
		})
	})
}
