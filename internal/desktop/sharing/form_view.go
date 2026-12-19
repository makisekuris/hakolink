package sharing

import (
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func (v View) shareFormDialog(c *ui.Context) {
	f := &v.form
	if !f.open {
		return
	}
	path := f.files[f.index]
	t := c.Theme()
	const title = "配置共享链接"
	busy := v.publication != nil
	var limits history.ShareLimits
	var valid bool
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
		limits, valid = shareLimitFields(c, &f.lifetimeHours, &f.maxRequests, "从开始共享时计时。", busy)

		if busy {
			ui.Text(c, "正在创建共享链接…").Role(ui.RoleStatus).TextColor(t.TextMuted).FontSize(13)
		} else if f.issue != "" {
			ui.Text(c, f.issue).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13).Selectable()
		}
	}, func() {
		if f.index+1 < len(f.files) {
			components.Button(c, "跳过当前", components.Secondary, busy).OnClick(v.nextShareFile)
		}
		components.Button(c, "取消添加", components.Outline, busy).OnClick(v.closeShareForm)
		components.Button(c, "确认共享", components.Primary, busy || !valid).OnClick(func() {
			server := v.Server()
			f.issue = ""
			v.publishShare(c.Services().Invalidate, func() (share.Share, error) {
				return server.ShareWithLimits(path, limits)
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
