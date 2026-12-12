package desktop

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

type shareForm struct {
	open                       bool
	files                      []string
	index                      int
	saved                      map[string]history.ShareLimits
	lifetimeHours, maxRequests string
	issue                      string
}

func (a *application) chooseFiles() {
	if a.server == nil || a.picking {
		return
	}
	a.picking = true
	server, window := a.server, a.window
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: window, Title: "选择要共享的文件", ButtonLabel: "选择", Multiple: true,
		})
		window.Update(func() {
			if a.server != server {
				return // The picker belonged to a stopped service.
			}
			a.picking = false
			if err != nil {
				a.report("无法选择文件", err.Error())
				return
			}
			a.sharePaths(paths)
		})
	}()
}

func (a *application) sharePaths(paths []string) {
	if a.server == nil || a.picking || len(paths) == 0 {
		return
	}
	f := shareForm{open: true, saved: make(map[string]history.ShareLimits, len(paths))}
	for _, path := range paths {
		path, err := filepath.Abs(path)
		if err != nil {
			a.report("无法选择文件", err.Error())
			return
		}
		if _, selected := f.saved[path]; !selected {
			f.files = append(f.files, path)
			f.saved[path] = history.ShareLimits{}
		}
	}
	for _, row := range a.history.Files() {
		if _, selected := f.saved[row.File.Path]; selected {
			f.saved[row.File.Path] = row.File.Limits
		}
	}
	a.picking, a.shareForm = true, f
	a.shareForm.loadCurrent()
}

func (f *shareForm) loadCurrent() {
	limits := f.saved[f.files[f.index]]
	f.lifetimeHours, f.maxRequests, f.issue = "", "", ""
	if limits.LifetimeHours > 0 {
		f.lifetimeHours = strconv.FormatInt(limits.LifetimeHours, 10)
	}
	if limits.MaxRequests > 0 {
		f.maxRequests = strconv.FormatUint(limits.MaxRequests, 10)
	}
}

func (a *application) nextShareFile() {
	f := &a.shareForm
	f.index++
	if f.index == len(f.files) {
		a.closeShareForm()
		return
	}
	f.loadCurrent()
}

func (a *application) closeShareForm() {
	a.shareForm = shareForm{}
	a.picking = false
}

// A stopped service drops its result channel. The worker can finish without
// updating the next service's dialog or changing its selection.
func (a *application) publishShare(invalidate func(), publish func() (share.Share, error)) {
	result := make(chan error, 1)
	a.publication = result
	a.picking = true
	go func() {
		_, err := publish()
		result <- err
		invalidate()
	}()
}

func (a *application) finishPublication() {
	select {
	case err := <-a.publication:
		a.publication = nil
		if a.shareForm.open {
			if err != nil {
				a.shareForm.issue = "无法共享文件：" + err.Error()
			} else {
				a.nextShareFile()
			}
		} else {
			a.picking = false
			if err != nil {
				a.report("无法开启共享", err.Error())
			}
		}
	default:
	}
}

func (f *shareForm) parseLifetimeHours() (int64, error) {
	value := strings.TrimSpace(f.lifetimeHours)
	if value == "" {
		return 0, nil
	}
	hours, err := strconv.ParseInt(value, 10, 64)
	if err != nil || hours <= 0 {
		return 0, errors.New("有效期必须是正整数小时。")
	}
	return hours, (history.ShareLimits{LifetimeHours: hours}).Validate()
}

func (f *shareForm) parseMaxRequests() (uint64, error) {
	value := strings.TrimSpace(f.maxRequests)
	if value == "" {
		return 0, nil
	}
	requests, err := strconv.ParseUint(value, 10, 64)
	if err != nil || requests == 0 {
		return 0, errors.New("下载次数必须是正整数。")
	}
	return requests, nil
}

func shareLifetimePreview(hours int64) string {
	days := hours / 24
	if remainder := hours % 24; remainder != 0 {
		return fmt.Sprintf("%d 天 %d 小时 =", days, remainder)
	}
	return fmt.Sprintf("%d 天 =", days)
}
