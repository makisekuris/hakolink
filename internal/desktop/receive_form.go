package desktop

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/share"
)

const (
	mebibyte = 1 << 20
	gibibyte = 1024 * mebibyte
)

type receiveForm struct {
	open, noExpiry              bool
	key, minutes, maxMiB, issue string
	space                       share.ReceiveSpace
	spaceErr                    error
	estimatedSpace              bool
}

func (a *application) newReceiveForm() {
	r := &a.receive
	r.form = receiveForm{
		open:    true,
		minutes: strconv.FormatInt(int64(share.ReceiveLinkLifetime/time.Minute), 10),
	}
	r.previewSpace()
	if r.form.spaceErr == nil {
		limit := min(r.form.space.MaxFileBytes(), share.ReceiveDefaultMaxBytes)
		r.form.maxMiB = strconv.FormatInt(limit/mebibyte, 10)
	}
}

func (r *receiveControls) previewSpace() {
	dir := r.directory
	for {
		r.form.space, r.form.spaceErr = share.ReceiveDirectorySpace(dir)
		parent := filepath.Dir(dir)
		if r.directory != r.downloads || !errors.Is(r.form.spaceErr, os.ErrNotExist) || parent == dir {
			break
		}
		// Confirming a session creates missing parts of the system Downloads path.
		dir = parent
	}
	r.form.estimatedSpace = r.form.spaceErr == nil && dir != r.directory
}

func (f *receiveForm) lifetime() (time.Duration, error) {
	if f.noExpiry {
		return 0, nil
	}
	minutes, err := strconv.ParseInt(strings.TrimSpace(f.minutes), 10, 64)
	if err != nil || minutes <= 0 || minutes > math.MaxInt64/int64(time.Minute) {
		return 0, errors.New("请输入有效的正整数分钟数。")
	}
	return time.Duration(minutes) * time.Minute, nil
}

func (f *receiveForm) fileLimit() (int64, error) {
	maxMiB := f.space.MaxFileBytes() / mebibyte
	if maxMiB == 0 {
		return 0, errors.New("可用空间不足 1 MiB，无法开启接收链接。")
	}
	size, err := f.parseLimitMiB()
	if size > maxMiB {
		return 0, fmt.Errorf("单文件上限超过可用空间，最多可填 %d MiB。", maxMiB)
	}
	if err != nil || size <= 0 {
		return 0, errors.New("单文件上限必须是正整数（MiB）。")
	}
	return size * mebibyte, nil
}

func (f *receiveForm) parseLimitMiB() (int64, error) {
	return strconv.ParseInt(strings.TrimSpace(f.maxMiB), 10, 64)
}

func (a *application) confirmReceive(lifetime time.Duration, maxBytes int64) {
	f := &a.receive.form
	if a.receive.directory == a.receive.downloads {
		if err := os.MkdirAll(a.receive.directory, 0o700); err != nil {
			f.issue = "无法打开下载文件夹：" + err.Error()
			return
		}
	}
	path, err := a.server.OpenReceive(share.ReceiveOptions{
		Key: f.key, Directory: a.receive.directory, Lifetime: lifetime, MaxBytes: maxBytes, OnStart: a.onReceiveStart(),
	})
	if err != nil {
		a.receive.previewSpace()
		f.issue = "无法开启接收链接：" + err.Error()
		return
	}
	number := a.receive.sessionNumber(path)
	f.open = false
	a.receive.list.ScrollTo(0, ui.Start)
	a.showReceiveLinks(path, number)
}
