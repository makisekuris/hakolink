package sharing

import (
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func (v View) shareFormDialog(c *ui.Context, files []share.Share) {
	f := &v.form
	if !f.open {
		return
	}
	path := f.files[f.index]
	t := c.Theme()
	busy := v.publication != nil
	var limits history.ShareLimits
	target, saved := f.target, f.saved[path]
	existing := target.ID != "" && saved != nil
	duplicate := existing && saved.Membership.GroupID == target.ID
	title := "配置共享链接"
	if duplicate {
		title = "检查已有文件"
	} else if existing {
		title = "移动已有文件"
	}
	valid := true
	components.FormDialog(c.Key(path), &f.open, title, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, filepath.Base(path)).Grow(1).MinWidth(0).FontWeight(600).
				SingleLine().TruncateMiddle().Tooltip(path)
			if len(f.files) > 1 {
				ui.Textf(c, "第 %d / %d 个文件", f.index+1, len(f.files)).FontSize(13).
					TextColor(t.TextMuted).FontFeatures("tnum").Shrink(0)
			}
		})
	}, func() {
		if len(v.groups) > 0 || target.ID != "" {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "目标分组").FontWeight(600)
				v.importDestination(c, target, "不指定分组", busy, func(g history.Group) {
					f.target, f.issue = g, ""
				}).Grow(1).Basis(0).MinWidth(0)
			})
		}
		if !existing {
			limits, valid = shareLimitFields(c, &f.lifetimeHours, &f.maxRequests, "从开始共享时计时。", busy)
		}
		switch {
		case duplicate:
			ui.Text(c, "目标分组已有此路径的记录，文件版本一致时将跳过。").FontSize(13).TextColor(t.TextMuted)
		case existing:
			impact := v.moveImpact(files, selection{path: *saved}, target.ID)
			ui.Text(c, "仅移动已有文件，保留共享状态、下载限制和记录。").FontSize(13).TextColor(t.TextMuted)
			if impact.closes > 0 {
				ui.Text(c, "移出后，原分组的链接将关闭。").FontSize(13).TextColor(t.TextMuted)
			}
			if impact.enabled > 0 {
				groupVisibilityNotice(c, impact.visible)
			}
		case target.ID != "":
			groupVisibilityNotice(c, 1)
		case saved != nil && saved.Membership.GroupID != "":
			ui.Text(c, "同一版本的文件会保留原分组。").FontSize(13).TextColor(t.TextMuted)
		}

		if busy {
			ui.Text(c, "正在处理文件…").Role(ui.RoleStatus).TextColor(t.TextMuted).FontSize(13)
		} else if f.issue != "" {
			ui.Text(c, f.issue).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13).
				MaxLines(3).TruncateMiddle().Tooltip(f.issue).Selectable()
			if existing {
				ui.Text(c, "如需共享新版本，请选择「不指定分组」后重新确认共享。").FontSize(13).TextColor(t.TextMuted)
			}
		}
	}, func() {
		more := f.index+1 < len(f.files)
		if more && (!duplicate || f.issue != "") {
			components.Button(c, "跳过当前", components.Secondary, busy).OnClick(v.nextShareFile)
		}
		cancel := components.Button(c, "取消添加", components.Outline, busy).OnClick(v.closeShareForm)
		if target.ID != "" {
			cancel.AutoFocus()
		}
		action := "确认共享"
		switch {
		case duplicate && f.issue != "":
			action = "重试"
		case duplicate:
			action = "完成"
			if more {
				action = "下一项"
			}
		case existing:
			action = "确认移动"
		}
		components.Button(c, action, components.Primary, busy || !valid).OnClick(func() {
			server := v.Server()
			f.issue = ""
			v.publishShare(c.Services().Invalidate, func() error {
				if target.ID != "" {
					return server.ImportGroupFile(target, path, saved, limits)
				}
				_, err := server.ShareWithLimits(path, limits)
				return err
			})
		})
	})
	if !f.open {
		if busy {
			f.open = true // A confirmed publication still owns this dialog.
		} else {
			v.closeShareForm()
		}
	}
}

func shareLimitFields(c *ui.Context, lifetimeHours, maxRequests *string, hint string, busy bool) (history.ShareLimits, bool) {
	lifetime := components.Field(c, "hours", "有效期（小时）", hint, lifetimeHours, func() {
		if hours, err := parseLifetimeHours(*lifetimeHours); err == nil && hours > 24 {
			ui.Text(c, shareLifetimePreview(hours)).FontSize(13).TextColor(c.Theme().TextMuted).SingleLine().Shrink(0)
		}
	})
	lifetime.Placeholder("不限时").Disabled(busy)
	hours, hoursErr := parseLifetimeHours(*lifetimeHours)
	components.FieldError(c, lifetime, hoursErr)

	count := components.Field(c, "requests", "下载次数", "", maxRequests, nil)
	count.Placeholder("不限次数").Disabled(busy)
	requests, requestsErr := parseMaxRequests(*maxRequests)
	components.FieldError(c, count, requestsErr)
	return history.ShareLimits{LifetimeHours: hours, MaxRequests: requests}, hoursErr == nil && requestsErr == nil
}

func (v View) importDestination(c *ui.Context, target history.Group, fallback string, busy bool, change func(history.Group)) ui.Element {
	label := fallback
	if target.ID != "" {
		label = target.Name
	}
	button := components.ButtonBase(c.Key("target"), components.Outline, busy || len(v.groups) == 0 && target.ID == "").
		Label("目标分组").Tooltip(label).Padding(5, 10).Gap(10).Height(34)
	button.Justify(ui.SpaceBetween)
	button.Children(func() {
		ui.Text(c, label).SingleLine().TruncateMiddle().Shrink(1)
		ui.Icon(c, groupChevron).Size(14, 14).Rotate(90).AccessHidden(true)
	}).PopoverMenuButton(func(m *ui.Menu) {
		if m.Item(fallback).Radio(target.ID == "").Chosen() {
			change(history.Group{})
		}
		m.Separator()
		for _, group := range v.groups {
			if m.Item(group.Name).ID(group.ID).Radio(target.ID == group.ID).Chosen() {
				change(group)
			}
		}
	}, ui.PopoverMenuButtonOptions{At: ui.AnchorBottomStart, Self: ui.AnchorTopStart})
	return button
}
