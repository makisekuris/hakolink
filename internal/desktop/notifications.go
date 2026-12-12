package desktop

import (
	"errors"
	"fmt"
	"runtime"

	"github.com/egoist/mygo"

	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

type notifications struct {
	enabled bool
	issue   string
}

func (a *application) initNotifications() {
	a.notifications.enabled = mygo.NotificationsSupported()
	if !a.notifications.enabled {
		a.notifications.issue = "当前桌面不支持系统通知。"
		if runtime.GOOS == "darwin" {
			a.notifications.issue = "Tip: 从 macOS 应用包（.app）打开，可在上传开始时收到系统通知。"
		}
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
			body := fmt.Sprintf("%s 正在发送「%s」", file.IP, file.Name)
			if file.Total >= 0 {
				body += "（" + transferfmt.ByteSize(uint64(file.Total)) + "）"
			}
			err := mygo.NewNotification(mygo.NotificationOptions{
				Title: "开始接收文件", Body: body, Group: "incoming-files",
			}).ShowContext(ctx)
			if ctx.Err() != nil {
				return
			}
			window.Update(func() {
				if ctx.Err() != nil {
					return
				}
				switch {
				case errors.Is(err, mygo.ErrNotificationsDenied):
					a.notifications.issue = "系统通知权限已关闭。可在系统设置中允许此应用发送通知。"
				case err != nil:
					a.notifications.issue = "系统通知发送失败：" + err.Error()
				default:
					a.notifications.issue = ""
				}
			})
		}()
	}
}
