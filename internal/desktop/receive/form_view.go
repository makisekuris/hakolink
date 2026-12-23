package receive

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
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
	components.FormDialog(c.Key("new-receive-session"), &f.open, locales.ReceiveFormTitle(), nil, func() {
		keyErr := f.keyField(c)
		var lifetimeErr, sizeErr error
		lifetime, lifetimeErr = f.lifetimeField(c)
		maxBytes, sizeErr = f.fileLimitField(c)
		valid = keyErr == nil && lifetimeErr == nil && sizeErr == nil
		t := c.Theme()
		ui.Text(c, locales.ReceiveSavedTo(v.Directory)).FontSize(13).TextColor(t.TextMuted).
			SingleLine().TruncateMiddle().Tooltip(v.Directory)
		if f.estimatedSpace {
			ui.Text(c, locales.ReceiveEstimatedCapacity()).FontSize(13).TextColor(t.TextMuted)
		}
		if f.issue != nil && valid {
			ui.Text(c, f.issue()).Role(ui.RoleAlert).TextColor(t.Danger).FontSize(13).Selectable()
		}
	}, func() {
		server := v.Server()
		components.Button(c, locales.CommonCancel(), components.Outline, false).OnClick(func() { f.open = false })
		components.Button(c, locales.ReceiveConfirmStart(), components.Primary, !valid).OnClick(func() {
			v.confirmSession(server, lifetime, maxBytes)
		})
	})
}

func (f *form) keyField(c *ui.Context) error {
	input := components.Field(c, "receive-key", locales.ReceiveKey(), locales.ReceiveKeyHint(), &f.key, nil)
	if input.Changed() {
		f.issue = nil
	}
	err := share.ValidateReceiveKey(f.key)
	if err != nil {
		components.FieldError(c, input, err).Selectable()
	}
	return err
}

func (f *form) lifetimeField(c *ui.Context) (time.Duration, error) {
	noExpiryLabel := locales.CommonNever()
	var noExpiry ui.Element
	minutes := components.Field(c, "receive-minutes", locales.ReceiveMinutes(), locales.ReceiveMinutesHint(), &f.minutes, func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
			caption := ui.Text(c, noExpiryLabel).FontSize(13).AccessHidden(true).Cursor(ui.CursorPointer)
			captionClicked := caption.Clicked()
			if captionClicked {
				// LabelledBy forwards clicks on the next build pass, after a confirm click can read the lifetime.
				f.noExpiry = !f.noExpiry
				f.issue = nil
			}
			noExpiry = ui.Switch(c.Key("receive-no-expiry"), &f.noExpiry).Label(noExpiryLabel)
			if captionClicked {
				noExpiry.Focus()
			}
		})
	})
	minutes.Disabled(f.noExpiry)
	if minutes.Changed() || noExpiry.Changed() {
		f.issue = nil
	}
	lifetime, err := f.lifetime()
	if f.noExpiry {
		notice := ui.Text(c, locales.ReceiveNoExpiryNotice()).Role(ui.RoleStatus).TextColor(c.Theme().Warning).FontSize(13)
		noExpiry.DescribedBy(notice)
	} else if err != nil {
		components.FieldError(c, minutes, err).Selectable()
	}
	return lifetime, err
}

func (f *form) fileLimitField(c *ui.Context) (int64, error) {
	var conversion ui.Element
	input := components.Field(c, "receive-limit", locales.ReceiveLimitMiB(), locales.ReceiveLimitMiBHint(), &f.maxMiB, func() {
		const mibPerGiB = gibibyte / mebibyte
		if size, err := f.parseLimitMiB(); err == nil && size > mibPerGiB {
			gib := strconv.FormatFloat(float64(size)/mibPerGiB, 'f', -1, 64)
			conversion = ui.Text(c, locales.ReceiveGiBConversion(gib)).FontSize(13).TextColor(c.Theme().TextMuted).FontFeatures("tnum").SingleLine().Shrink(0)
		}
	})
	if conversion != (ui.Element{}) {
		input.DescribedBy(conversion)
	}
	if input.Changed() {
		f.issue = nil
	}
	if f.spaceErr != nil {
		message := ui.Text(c, locales.ReceiveDiskSpaceUnavailable()).
			Role(ui.RoleAlert).TextColor(c.Theme().Danger).FontSize(13).Tooltip(locales.Error(f.spaceErr))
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
	capacity := ui.Text(c, locales.ReceiveDiskCapacity(transferfmt.ByteSize(f.space.Available), transferfmt.ByteSize(f.space.Total))).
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
		hint, color = locales.ReceiveSpaceWarning(), t.Warning
	case share.ReceiveSpaceCritical:
		hint, color = locales.ReceiveSpaceCritical(), t.Danger
	default:
		return limit, nil
	}
	message := ui.Text(c, hint).Role(ui.RoleStatus).TextColor(color).FontSize(13)
	input.DescribedBy(message).Background(t.Surface.Mix(color, .12)).BorderColor(color)
	return limit, nil
}
