package locales

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"

	"hakolink/internal/lan"
)

// Keep device names and OS-provided labels intact. Only the built-in
// descriptions for loopback and wired interfaces belong to HakoLink.
func NetworkName(a lan.Address) string {
	switch {
	case a.Prefix.Addr().IsLoopback():
		return NetworkLocal()
	case a.Label == lan.WiredLabel && a.Interface != a.Label:
		a.Label = NetworkWired()
	}
	return a.DisplayName()
}

func formatLocale() string {
	lang := i18n.Locale()
	if mygo.App.IsReady() {
		return mygo.App.Region().FormatLocale(lang)
	}
	return lang
}

func LocalDateTime(t time.Time) string {
	if t.IsZero() {
		return CommonNoRecord()
	}
	return i18n.FormatDate(formatLocale(), t.Local(), i18n.DateOptions{Date: i18n.MediumStyle, Time: i18n.MediumStyle})
}

func LocalTime(t time.Time) string {
	return i18n.FormatDate(formatLocale(), t.Local(), i18n.DateOptions{Time: i18n.MediumStyle})
}

// Minute and DateMinute use the same time zone as the deadline comparison.
func Minute(t time.Time) string {
	return i18n.FormatDate(formatLocale(), t, i18n.DateOptions{Time: i18n.ShortStyle})
}

func DateMinute(t time.Time) string {
	return i18n.FormatDate(formatLocale(), t, i18n.DateOptions{Date: i18n.ShortStyle, Time: i18n.ShortStyle})
}
