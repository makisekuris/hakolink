package sharing

import (
	"errors"
	"strconv"
	"strings"

	"hakolink/internal/desktop/locales"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

type shareForm struct {
	open                       bool
	files                      []string
	index                      int
	saved                      map[string]history.ShareLimits
	lifetimeHours, maxRequests string
	issue                      error
}

func (f *shareForm) loadCurrent() {
	limits := f.saved[f.files[f.index]]
	f.lifetimeHours, f.maxRequests, f.issue = "", "", nil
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
				p.form.issue = err
			} else {
				v.nextShareFile()
			}
		} else if err != nil {
			v.Report(locales.ShareUnableToShare(), locales.Error(err))
		}
	default:
	}
}

func parseLifetimeHours(text string) (int64, error) {
	value := strings.TrimSpace(text)
	if value == "" {
		return 0, nil
	}
	hours, err := strconv.ParseInt(value, 10, 64)
	if err != nil || hours <= 0 {
		return 0, errors.New(locales.ShareLifetimePositive())
	}
	return hours, (history.ShareLimits{LifetimeHours: hours}).Validate()
}

func parseMaxRequests(text string) (uint64, error) {
	value := strings.TrimSpace(text)
	if value == "" {
		return 0, nil
	}
	requests, err := strconv.ParseUint(value, 10, 64)
	if err != nil || requests == 0 {
		return 0, errors.New(locales.ShareDownloadCountPositive())
	}
	return requests, nil
}

func shareLifetimePreview(hours int64) string {
	days := hours / 24
	if remainder := hours % 24; remainder != 0 {
		return locales.ShareLifetimePreviewHours(int(days), int(remainder))
	}
	return locales.ShareLifetimePreviewDays(int(days))
}
