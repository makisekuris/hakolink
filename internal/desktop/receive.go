package desktop

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hakolink/internal/share"
)

type receiveControls struct {
	directory, downloads string
	choosing             bool
	notifications        bool
	notificationIssue    string
	form                 receiveForm
	rates                receiveRates
	list                 ui.ListState
	previous             []receiveRow   // Sessions from stopped servers, newest first.
	currentNumbers       map[string]int // A path can be reused after the server restarts.
	focusAfterRenew      int
	lastNumber           int
}

type receiveRow struct {
	share.ReceiveSession
	number int
}

func (r *receiveControls) sessionNumber(linkPath string) int {
	if number := r.currentNumbers[linkPath]; number != 0 {
		return number
	}
	if r.currentNumbers == nil {
		r.currentNumbers = make(map[string]int)
	}
	r.lastNumber++
	r.currentNumbers[linkPath] = r.lastNumber
	return r.lastNumber
}

func (r *receiveControls) rows(live []share.ReceiveSession) []receiveRow {
	rows := make([]receiveRow, len(live), len(live)+len(r.previous))
	// Snapshots arrive newest first. Assign any unseen numbers in creation order.
	for i := len(live) - 1; i >= 0; i-- {
		rows[i] = receiveRow{ReceiveSession: live[i], number: r.sessionNumber(live[i].LinkPath)}
	}
	return append(rows, r.previous...)
}

func (a *application) initReceiving() {
	dir, err := mygo.App.Path(mygo.PathDownloads)
	if err != nil {
		a.report("无法读取下载文件夹", err.Error())
	} else if filepath.IsAbs(dir) {
		a.receive.downloads, a.receive.directory = dir, dir
	}
	a.receive.notifications = mygo.NotificationsSupported()
	if !a.receive.notifications {
		a.receive.notificationIssue = "当前桌面不支持系统通知。"
		if runtime.GOOS == "darwin" {
			a.receive.notificationIssue = "Tip: 从 macOS 应用包（.app）打开，可在上传开始时收到系统通知。"
		}
	}
}

func (a *application) chooseReceiveDirectory() {
	a.receive.choosing = true
	window, initial := a.window, a.form.directory
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: window, Title: "选择接收文件夹", ButtonLabel: "选择",
			DefaultPath: initial, Directory: true, CreateDirectories: true,
		})
		window.Update(func() {
			a.receive.choosing = false
			if !a.settingsOpen {
				return
			}
			if err != nil {
				a.report("无法选择接收文件夹", err.Error())
			} else if len(paths) > 0 {
				a.form.directory = paths[0]
			}
		})
	}()
}

func (a *application) onReceiveStart() func(share.ReceivedFile) {
	if !a.receive.notifications {
		return nil
	}
	ctx, window := a.serving, a.window
	return func(file share.ReceivedFile) {
		// The first notification may wait for system permission. The upload
		// continues while that prompt is open.
		go func() {
			body := fmt.Sprintf("%s 正在发送「%s」", file.IP, file.Name)
			if file.Total >= 0 {
				body += "（" + byteSize(uint64(file.Total)) + "）"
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
					a.receive.notificationIssue = "系统通知权限已关闭。可在系统设置中允许此应用发送通知。"
				case err != nil:
					a.receive.notificationIssue = "系统通知发送失败：" + err.Error()
				default:
					a.receive.notificationIssue = ""
				}
			})
		}()
	}
}
