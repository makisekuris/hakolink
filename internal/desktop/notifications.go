package desktop

import (
	"errors"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"

	"hakolink/internal/desktop/locales"
	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

type notifications struct {
	enabled bool
	err     error
}

func (a *application) initNotifications() {
	a.notifications.enabled = mygo.NotificationsSupported()
}

func (n notifications) issue() string {
	switch {
	case !n.enabled && runtime.GOOS == "darwin":
		return locales.NotificationMac()
	case !n.enabled:
		return locales.NotificationUnavailable()
	case errors.Is(n.err, mygo.ErrNotificationsDenied):
		return locales.NotificationDenied()
	case n.err != nil:
		return locales.NotificationFailed(n.err.Error())
	default:
		return ""
	}
}

func (a *application) onReceiveStart() func(share.ReceivedFile) {
	if !a.notifications.enabled {
		return nil
	}
	ctx, window := a.serving, a.window
	return func(file share.ReceivedFile) {
		// The first notification may wait for system permission. The upload
		// continues while that prompt is open.
		go func() {
			messages := locales.In(i18n.Locale())
			body := messages.NotificationSending(file.IP, file.Name)
			if file.Total >= 0 {
				body = messages.NotificationWithSize(file.IP, file.Name, transferfmt.ByteSize(uint64(file.Total)))
			}
			err := mygo.NewNotification(mygo.NotificationOptions{
				Title: messages.NotificationStart(), Body: body, Group: "incoming-files",
			}).ShowContext(ctx)
			if ctx.Err() != nil {
				return
			}
			window.Update(func() {
				if ctx.Err() != nil {
					return
				}
				a.notifications.err = err
			})
		}()
	}
}
