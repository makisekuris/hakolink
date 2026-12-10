package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/share"
)

func (a *application) receiveFormDialog(c *ui.Context) {
	f := &a.receive.form
	t := c.Theme()
	width, height := c.Size()
	ui.Modal(c.Key("new-receive-session"), &f.open, func() {
		ui.Text(c, "新建接收会话").Role(ui.RoleHeading).FontSize(20).FontWeight(650)
		var lifetime time.Duration
		var maxBytes int64
		var valid bool
		ui.Scroll(c.Key("receive-fields")).Width(min(450, width-92)).MaxHeight(height - 164).Gap(8).Children(func() {
			keyErr := f.keyField(c)
			var lifetimeErr, sizeErr error
			lifetime, lifetimeErr = f.lifetimeField(c)
			maxBytes, sizeErr = f.fileLimitField(c)
			valid = keyErr == nil && lifetimeErr == nil && sizeErr == nil
			ui.Text(c, "保存到 "+a.receive.directory).FontSize(13).TextColor(t.TextMuted).
				SingleLine().TruncateMiddle().Tooltip(a.receive.directory)
			if f.estimatedSpace {
				ui.Text(c, "容量按上级文件夹估算。确认时会创建下载文件夹并重新检查容量。").FontSize(13).TextColor(t.TextMuted)
			}
			if f.issue != "" && valid {
				ui.Text(c, f.issue).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13).Selectable()
			}
		})
		ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
			desktopButton(c, "取消", buttonOutline, false).OnClick(func() { f.open = false })
			desktopButton(c, "确认开启", buttonPrimary, !valid).OnClick(func() {
				a.confirmReceive(lifetime, maxBytes)
			})
		})
	}).Label("新建接收会话")
}

func (f *receiveForm) keyField(c *ui.Context) error {
	t := c.Theme()
	var input ui.Element
	ui.Row(c).Gap(12).Children(func() {
		label := ui.Text(c, "接收码")
		hint := ui.Text(c, "4 位英文字母或数字，区分大小写。留空随机生成。").Grow(1).FontSize(13).TextColor(t.TextMuted)
		input = ui.TextInput(c.Key("receive-key"), &f.key).LabelledBy(label).DescribedBy(hint).Width(90).Height(34)
	})
	if input.Changed() {
		f.issue = ""
	}
	err := share.ValidateReceiveKey(f.key)
	if err != nil {
		message := ui.Text(c, err.Error()).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13)
		input.Invalid(true).ErrorMessage(message).BorderColor(t.Danger)
	}
	return err
}

func (f *receiveForm) lifetimeField(c *ui.Context) (time.Duration, error) {
	t := c.Theme()
	var minutes, noExpiry ui.Element
	ui.Row(c).Gap(12).Children(func() {
		label := ui.Text(c, "有效期（分钟）").Grow(1)
		minutes = ui.TextInput(c.Key("receive-minutes"), &f.minutes).LabelledBy(label).Width(90).Height(34)
		noExpiry = ui.Checkbox(c.Key("receive-no-expiry"), &f.noExpiry, "不失效").Shrink(0)
		minutes.Disabled(f.noExpiry)
	})
	if minutes.Changed() || noExpiry.Changed() {
		f.issue = ""
	}
	lifetime, err := f.lifetime()
	if f.noExpiry {
		notice := ui.Text(c, share.ReceiveNoExpiryNotice).Role(ui.RoleStatus).TextColor(t.Warning).FontSize(13)
		noExpiry.DescribedBy(notice)
	} else if err != nil {
		message := ui.Text(c, err.Error()).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13)
		minutes.Invalid(true).ErrorMessage(message)
	}
	return lifetime, err
}

func (f *receiveForm) fileLimitField(c *ui.Context) (int64, error) {
	t := c.Theme()
	var input ui.Element
	ui.Row(c).Gap(12).Children(func() {
		label := ui.Text(c, "单文件上限（MiB）").Grow(1)
		input = ui.TextInput(c.Key("receive-limit"), &f.maxMiB).LabelledBy(label).Width(130).Height(34)
	})
	if input.Changed() {
		f.issue = ""
	}
	if f.spaceErr != nil {
		message := ui.Text(c, "无法读取接收目录的磁盘容量。请检查设置中的接收文件夹。").
			Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13).Tooltip(f.spaceErr.Error())
		input.Disabled(true).DescribedBy(message)
		return 0, f.spaceErr
	}
	capacity := ui.Textf(c, "磁盘可用 %s / 总容量 %s", byteSize(f.space.Available), byteSize(f.space.Total)).
		FontSize(13).FontFeatures("tnum")
	input.DescribedBy(capacity)
	limit, err := f.fileLimit()
	if err != nil {
		message := ui.Text(c, err.Error()).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13).Selectable()
		input.Invalid(true).ErrorMessage(message).BorderColor(t.Danger)
		return 0, err
	}
	var hint string
	var color ui.Color
	switch f.space.Severity(limit) {
	case share.ReceiveSpaceWarning:
		hint, color = "单文件上限超过可用空间的 80%，请为其他文件留出空间。", t.Warning
	case share.ReceiveSpaceCritical:
		hint, color = "单文件上限超过可用空间的 90%，接收大文件可能会占用几乎全部可用空间。", t.Danger
	default:
		return limit, nil
	}
	message := ui.Text(c, hint).Role(ui.RoleStatus).TextColor(color).FontSize(13)
	input.DescribedBy(message).Background(t.Surface.Mix(color, .12)).BorderColor(color)
	return limit, nil
}
