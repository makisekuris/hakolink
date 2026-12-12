package desktop

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/share"
)

const transferFormInputWidth = 112

func (a *application) receiveFormDialog(c *ui.Context) {
	f := &a.receive.form
	t := c.Theme()
	width, height := c.Size()
	ui.Modal(c.Key("new-receive-session"), &f.open, func() {
		ui.Text(c, "新建接收会话").Role(ui.RoleHeading).FontSize(20).FontWeight(650)
		var lifetime time.Duration
		var maxBytes int64
		var valid bool
		ui.Scroll(c.Key("receive-fields")).Width(min(450, width-92)).MaxHeight(height-164).
			Padding(0, t.ScrollbarStyle.Resolve(t).TrackWidth, 0, 0).Gap(8).Children(func() {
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
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		label, hint := transferFieldLabel(c, "接收码", "4 位英文字母或数字，区分大小写。留空随机生成。")
		input = ui.TextInput(c.Key("receive-key"), &f.key).LabelledBy(label).DescribedBy(hint).
			Size(transferFormInputWidth, 34).Shrink(0)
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
	const noExpiryLabel = "不失效"
	t := c.Theme()
	var minutes, noExpiry ui.Element
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		label, hint := transferFieldLabel(c, "有效期（分钟）", "从开启接收时开始计时。")
		ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
			caption := ui.Text(c, noExpiryLabel).FontSize(13).AccessHidden(true).Cursor(ui.CursorPointer)
			captionClicked := caption.Clicked()
			// LabelledBy forwards clicks on the next build pass, after a confirm click can read the lifetime.
			if captionClicked {
				f.noExpiry = !f.noExpiry
				f.issue = ""
			}
			noExpiry = ui.Switch(c.Key("receive-no-expiry"), &f.noExpiry).Label(noExpiryLabel)
			if captionClicked {
				noExpiry.Focus()
			}
		})
		minutes = ui.TextInput(c.Key("receive-minutes"), &f.minutes).LabelledBy(label).DescribedBy(hint).
			Size(transferFormInputWidth, 34).Shrink(0).Disabled(f.noExpiry)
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
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		label, hint := transferFieldLabel(c, "单文件上限（MiB）", "每个文件单独计算。")
		var conversion ui.Element
		const mibPerGiB = gibibyte / mebibyte
		if size, err := f.parseLimitMiB(); err == nil && size > mibPerGiB {
			gib := strconv.FormatFloat(float64(size)/mibPerGiB, 'f', -1, 64)
			conversion = ui.Text(c, gib+" GiB =").FontSize(13).TextColor(t.TextMuted).FontFeatures("tnum").SingleLine().Shrink(0)
		}
		input = ui.TextInput(c.Key("receive-limit"), &f.maxMiB).LabelledBy(label).DescribedBy(hint).
			Size(transferFormInputWidth, 34).Shrink(0).DescribedBy(conversion)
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
	capacityColor := t.TextMuted
	switch {
	case f.space.Available < 10*gibibyte:
		capacityColor = t.Danger
	case f.space.Available <= 50*gibibyte:
		capacityColor = t.Warning
	}
	capacity := ui.Textf(c, "磁盘可用 %s / 总容量 %s", byteSize(f.space.Available), byteSize(f.space.Total)).
		FontSize(13).TextColor(capacityColor).FontFeatures("tnum")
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

func transferFieldLabel(c *ui.Context, title, subtitle string) (label, hint ui.Element) {
	ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
		label = ui.Text(c, title).Bold()
		hint = ui.Text(c, subtitle).FontSize(13).TextColor(c.Theme().TextMuted)
	})
	return label, hint
}
