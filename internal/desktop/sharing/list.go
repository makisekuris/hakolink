package sharing

import (
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

// List renders the shared-file queue. blockDrops is owned by the parent view:
// external modals such as Settings and link dialogs prevent file drops, while
// this panel also blocks drops behind its own drawer, removal dialog, or form.
func (v View) List(c *ui.Context, files []share.Share, blockDrops bool) {
	p := v.Panel
	running := v.Server() != nil
	zone := ui.Column(c).Grow(1)
	if running && !blockDrops && !p.busy() && p.selected == nil && !p.drawer.open && !p.removal.open {
		if paths := zone.DroppedFiles(); len(paths) > 0 {
			v.dropPaths(paths, c.Services().Invalidate)
		}
		if zone.FileDragOver() {
			zone.Radius(10).Background(c.Theme().SurfaceHover)
		}
	}
	zone.Children(func() {
		hint := locales.ShareServiceStoppedAddHint()
		if running {
			hint = locales.ShareDropAddHint()
		}
		rows := v.listRows(files)
		p.list.Key = func(i int) any { return rows[i].key() }
		components.TransferList(c, &p.list, len(rows), components.TransferListOptions{
			Label: locales.ShareFileList(), ToolbarLabel: locales.ShareFileActions(), EmptyHint: hint,
			AddLabel: locales.ShareAddShare(), AddTooltip: locales.ShareAddShareTooltip(),
			AddDisabled: !running || p.busy(), OnAdd: v.chooseFiles,
			Joined:  len(v.groups) > 0,
			Actions: func(add func() ui.Element) { v.groupActions(c, add, len(rows) == 0) },
		}, func(i int) {
			v.listRow(c, rows[i], i == 0)
		})
	})
}

type fileLinkControl struct {
	open, available, disabled bool
	status, hint              string
}

func (v View) file(c *ui.Context, file share.Share) {
	p := v.Panel
	link := p.fileLinkControl(file, v.Server() != nil)
	saved := v.saved[file.Path]
	components.TransferCard(c, link.available || len(file.Active) > 0, func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			if reason := SourceReason(file.Source); reason != "" {
				v.sourceProblemButton(c, file, reason)
			}
			title := ui.ButtonBase(c.Key("details")).Grow(1).Basis(0).MinWidth(0).
				Justify(ui.Start).Radius(c.Theme().Radius).Role(ui.RoleButton).
				Label(locales.ShareViewFileDetails(file.Name)).Tooltip(file.Path).Cursor(ui.CursorPointer)
			title.Children(func() {
				name := components.TransferTitle(c, file.Name).TruncateMiddle().Shrink(1)
				if title.Hovered() {
					name.Underline()
				}
			})
			if p.selected != nil {
				title.Label(locales.ShareSwitchSelection(file.Name)).Disabled(saved == nil).OnClick(func() {
					p.selected.toggle(saved)
				})
			} else {
				title.OnClick(func() { p.drawer = drawerState{path: file.Path, open: true} })
			}
		})
		components.SummaryRow(c).Children(func() {
			components.SummaryStatus(c, transferfmt.ByteSize(uint64(file.Size)), "", link.status, link.available)
			fileRequestStatus(c, file)
			fileRestrictionTags(c, file)
		})
	}, func() {
		if p.selected != nil {
			_, checked := p.selected[file.Path]
			ui.Checkbox(c.Key("pick"), &checked, "").Label(locales.ShareSelectFile(file.Name)).Description(file.Path).
				Padding(8).Disabled(saved == nil).OnChange(func() { p.selected.toggle(saved) })
			return
		}
		components.ShareButton(c.Key("share-links"), locales.ShareFileLink(file.Name), link.available, func() {
			v.ShowLinks(file.LinkPath, file.Name)
		})
		switchElement := components.LinkSwitch(c.Key("share-toggle"), &link.open, link.available, link.disabled,
			locales.ShareFileSwitchLabel(file.Name), link.hint)
		switchElement.OnChange(func() {
			server := v.Server()
			if server == nil {
				return
			}
			if !link.open {
				if err := server.Revoke(file.ID); err != nil {
					v.Report(locales.ShareUnableToCloseShare(), locales.Error(err))
				}
				return
			}
			v.publishShare(c.Services().Invalidate, func() (share.Share, error) {
				return server.ShareSaved(file.File)
			})
		})
		if saved != nil {
			v.fileMenu(c, saved)
		}
		components.RemoveButton(c.Key("remove"), file.Name, p.busy()).Description(file.Path).
			OnClick(func() {
				p.removal = removeDialog{open: true, name: file.Name, path: file.Path}
			})
	}, nil)
}

func (p *Panel) fileLinkControl(file share.Share, running bool) fileLinkControl {
	open := hasShareLink(file)
	sharing := file.Published()
	checking := p.sources != nil && p.sources.checking(file.File)
	label, hint := locales.ShareNotShared(), locales.ShareNotSharedHint()
	if sharing {
		label, hint = locales.ShareSharing(), locales.ShareSharingHint()
	} else if open {
		if file.Source.Kind == share.SourceWaiting {
			label, hint = locales.ShareWaitingRestore(), SourceReason(file.Source)
		} else {
			label, hint = locales.SharePaused(), locales.SharePausedHint()
		}
	} else if checking {
		label, hint = locales.ShareChecking(), locales.ShareCheckingHint()
	} else if reason := SourceReason(file.Source); reason != "" {
		hint = reason
	} else if !running {
		hint = locales.ShareServerStoppedHint()
	}
	return fileLinkControl{
		open: open, available: sharing, disabled: !running || p.batch.result != nil || (!open && (checking || p.busy())),
		status: label, hint: hint,
	}
}

func (v View) sourceProblemButton(c *ui.Context, file share.Share, reason string) {
	t := c.Theme()
	const size = components.TransferTitleHeight
	button := components.ButtonBase(c.Key("source-issue"), components.Outline, false).Size(size, size).MinHeight(size).Shrink(0).Center().Radius(size / 2).
		Label(locales.ShareViewSourceProblem(file.Name)).Description(reason).Tooltip(reason)
	if button.Hovered() {
		button.Background(t.SurfacePressed)
	}
	button.Children(func() { ui.Icon(c, sourceProblemMark).Size(20, 20).TextColor(t.Danger).AccessHidden(true) })
	button.OnClick(func() {
		title, detail := SourceProblem(file.File, reason)
		v.Report(title, detail)
	})
}
