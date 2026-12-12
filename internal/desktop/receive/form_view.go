package receive

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

func (v View) formDialog(c *ui.Context) {
	f := &v.form
	if !f.open {
		return
	}
	var lifetime time.Duration
	var maxBytes int64
	var valid bool
	components.FormDialog(c.Key("new-receive-session"), &f.open, "新建接收会话", nil, func() {
		keyErr := f.keyField(c)
		var lifetimeErr, sizeErr error
		lifetime, lifetimeErr = f.lifetimeField(c)
		maxBytes, sizeErr = f.fileLimitField(c)
		valid = keyErr == nil && lifetimeErr == nil && sizeErr == nil
		t := c.Theme()
		ui.Text(c, "保存到 "+v.Directory).FontSize(13).TextColor(t.TextMuted).
			SingleLine().TruncateMiddle().Tooltip(v.Directory)
		if f.estimatedSpace {
			ui.Text(c, "容量按上级文件夹估算。确认时会创建下载文件夹并重新检查容量。").FontSize(13).TextColor(t.TextMuted)
		}
		if f.issue != "" && valid {
			ui.Text(c, f.issue).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13).Selectable()
		}
	}, func() {
		server := v.Server()
		components.Button(c, "取消", components.Outline, false).OnClick(func() { f.open = false })
		components.Button(c, "确认开启", components.Primary, !valid).OnClick(func() {
			v.confirmSession(server, lifetime, maxBytes)
		})
	})
}

func (f *form) keyField(c *ui.Context) error {
	input := components.Field(c, "receive-key", "接收码", "4 位英文字母或数字，区分大小写。留空随机生成。", &f.key, nil)
	if input.Changed() {
		f.issue = ""
	}
	err := share.ValidateReceiveKey(f.key)
	if err != nil {
		components.FieldError(c, input, err).Selectable()
	}
	return err
}

func (f *form) lifetimeField(c *ui.Context) (time.Duration, error) {
	const noExpiryLabel = "不失效"
	var noExpiry ui.Element
	minutes := components.Field(c, "receive-minutes", "有效期（分钟）", "从开启接收时开始计时。", &f.minutes, func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
			caption := ui.Text(c, noExpiryLabel).FontSize(13).AccessHidden(true).Cursor(ui.CursorPointer)
			captionClicked := caption.Clicked()
			if captionClicked {
				// LabelledBy forwards clicks on the next build pass, after a confirm click can read the lifetime.
				f.noExpiry = !f.noExpiry
				f.issue = ""
			}
			noExpiry = ui.Switch(c.Key("receive-no-expiry"), &f.noExpiry).Label(noExpiryLabel)
			if captionClicked {
				noExpiry.Focus()
			}
		})
	})
	minutes.Disabled(f.noExpiry)
	if minutes.Changed() || noExpiry.Changed() {
		f.issue = ""
	}
	lifetime, err := f.lifetime()
	if f.noExpiry {
		notice := ui.Text(c, share.ReceiveNoExpiryNotice).Role(ui.RoleStatus).TextColor(c.Theme().Warning).FontSize(13)
		noExpiry.DescribedBy(notice)
	} else if err != nil {
		components.FieldError(c, minutes, err).Selectable()
	}
	return lifetime, err
}

func (f *form) fileLimitField(c *ui.Context) (int64, error) {
	var conversion ui.Element
	input := components.Field(c, "receive-limit", "单文件上限（MiB）", "每个文件单独计算。", &f.maxMiB, func() {
		const mibPerGiB = gibibyte / mebibyte
		if size, err := f.parseLimitMiB(); err == nil && size > mibPerGiB {
			gib := strconv.FormatFloat(float64(size)/mibPerGiB, 'f', -1, 64)
			conversion = ui.Text(c, gib+" GiB =").FontSize(13).TextColor(c.Theme().TextMuted).FontFeatures("tnum").SingleLine().Shrink(0)
		}
	})
	if conversion != (ui.Element{}) {
		input.DescribedBy(conversion)
	}
	if input.Changed() {
		f.issue = ""
	}
	if f.spaceErr != nil {
		message := ui.Text(c, "无法读取接收目录的磁盘容量。请检查设置中的接收文件夹。").
			Role(ui.RoleAlert).TextColor(c.Theme().Danger).FontSize(13).Tooltip(f.spaceErr.Error())
		input.Disabled(true).DescribedBy(message)
		return 0, f.spaceErr
	}
	t := c.Theme()
	capacityColor := t.TextMuted
	switch {
	case f.space.Available < 10*gibibyte:
		capacityColor = t.Danger
	case f.space.Available <= 50*gibibyte:
		capacityColor = t.Warning
	}
	capacity := ui.Textf(c, "磁盘可用 %s / 总容量 %s", transferfmt.ByteSize(f.space.Available), transferfmt.ByteSize(f.space.Total)).
		FontSize(13).TextColor(capacityColor).FontFeatures("tnum")
	input.DescribedBy(capacity)
	limit, err := f.fileLimit()
	if err != nil {
		components.FieldError(c, input, err).Selectable()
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
