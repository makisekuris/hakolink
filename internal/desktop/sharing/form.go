package sharing

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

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

func (v View) nextShareFile() {
	f := &v.form
	f.index++
	if f.index == len(f.files) {
		v.closeShareForm()
		return
	}
	f.loadCurrent()
}

func (v View) closeShareForm() {
	v.form = shareForm{}
}

// publishShare delivers only through the result channel that belongs to the
// current form. ServerStopped drops that channel before a new session starts.
func (v View) publishShare(invalidate func(), publish func() (share.Share, error)) {
	result := make(chan error, 1)
	v.publication = result
	go func() {
		_, err := publish()
		result <- err
		invalidate()
	}()
}

func (v View) finishPublication() {
	p := v.Panel
	select {
	case err := <-p.publication:
		p.publication = nil
		if p.form.open {
			if err != nil {
				p.form.issue = "无法共享文件：" + err.Error()
			} else {
				v.nextShareFile()
			}
		} else if err != nil {
			v.Report("无法开启共享", err.Error())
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
