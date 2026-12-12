package desktop

import (
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

func (a *application) shareFormDialog(c *ui.Context) {
	f := &a.shareForm
	if !f.open {
		return
	}
	path := f.files[f.index]
	t := c.Theme()
	_, height := c.Size()
	const title = "配置共享链接"
	busy := a.publication != nil
	ui.Modal(c.Key(path), &f.open, func() {
		ui.Text(c, title).Role(ui.RoleHeading).FontSize(20).FontWeight(650)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, filepath.Base(path)).Grow(1).MinWidth(0).FontWeight(600).
				SingleLine().TruncateMiddle().Tooltip(path)
			if len(f.files) > 1 {
				ui.Textf(c, "第 %d / %d 个文件", f.index+1, len(f.files)).FontSize(13).
					TextColor(t.TextMuted).FontFeatures("tnum").Shrink(0)
			}
		})
		var limits history.ShareLimits
		var valid bool
		ui.Scroll(c.Key("share-fields")).MaxHeight(height - 194).Gap(8).Children(func() {
			var lifetime ui.Element
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				label, hint := transferFieldLabel(c, "有效期（小时）", "从开始共享时计时。")
				if hours, err := f.parseLifetimeHours(); err == nil && hours > 24 {
					ui.Text(c, shareLifetimePreview(hours)).FontSize(13).TextColor(t.TextMuted).SingleLine().Shrink(0)
				}
				lifetime = ui.TextInput(c.Key("hours"), &f.lifetimeHours).LabelledBy(label).DescribedBy(hint).
					Placeholder("不限时").Size(transferFormInputWidth, 34).Shrink(0).Disabled(busy)
			})
			hours, hoursErr := f.parseLifetimeHours()
			shareFieldError(c, lifetime, hoursErr)
			var count ui.Element
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				label := ui.Text(c, "下载次数").Bold().Grow(1).MinWidth(0)
				count = ui.TextInput(c.Key("requests"), &f.maxRequests).LabelledBy(label).
					Placeholder("不限次数").Size(transferFormInputWidth, 34).Shrink(0).Disabled(busy)
			})
			requests, requestsErr := f.parseMaxRequests()
			shareFieldError(c, count, requestsErr)
			limits = history.ShareLimits{LifetimeHours: hours, MaxRequests: requests}
			valid = hoursErr == nil && requestsErr == nil
			if busy {
				ui.Text(c, "正在创建共享链接…").Role(ui.RoleStatus).TextColor(t.TextMuted).FontSize(13)
			} else if f.issue != "" {
				ui.Text(c, f.issue).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13).Selectable()
			}
		})
		ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
			if f.index+1 < len(f.files) {
				desktopButton(c, "跳过当前", buttonSecondary, busy).OnClick(a.nextShareFile)
			}
			desktopButton(c, "取消添加", buttonOutline, busy).OnClick(a.closeShareForm)
			desktopButton(c, "确认共享", buttonPrimary, busy || !valid).OnClick(func() {
				server := a.server
				f.issue = ""
				a.publishShare(c.Services().Invalidate, func() (share.Share, error) {
					return server.ShareWithLimits(path, limits)
				})
			})
		})
	}).Width(490).Label(title)
	if !f.open {
		if busy {
			f.open = true // A confirmed publication still owns this dialog.
		} else {
			a.closeShareForm()
		}
	}
}

func shareFieldError(c *ui.Context, input ui.Element, err error) {
	if err == nil {
		return
	}
	message := ui.Text(c, err.Error()).Role(ui.RoleAlert).TextColor(c.Theme().Danger).FontSize(13)
	input.Invalid(true).ErrorMessage(message).BorderColor(c.Theme().Danger)
}
