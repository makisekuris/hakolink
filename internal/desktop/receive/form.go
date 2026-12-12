package receive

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

type form struct {
	open, noExpiry              bool
	key, minutes, maxMiB, issue string
	space                       share.ReceiveSpace
	spaceErr                    error
	estimatedSpace              bool
}

func (p *Panel) newForm(directory, downloads string) {
	p.form = form{
		open:    true,
		minutes: strconv.FormatInt(int64(share.ReceiveLinkLifetime/time.Minute), 10),
	}
	p.previewSpace(directory, downloads)
	if p.form.spaceErr == nil {
		limit := min(p.form.space.MaxFileBytes(), share.ReceiveDefaultMaxBytes)
		p.form.maxMiB = strconv.FormatInt(limit/mebibyte, 10)
	}
}

func (p *Panel) previewSpace(directory, downloads string) {
	dir := directory
	for {
		p.form.space, p.form.spaceErr = share.ReceiveDirectorySpace(dir)
		parent := filepath.Dir(dir)
		if directory != downloads || !errors.Is(p.form.spaceErr, os.ErrNotExist) || parent == dir {
			break
		}
		// Confirming a session creates missing parts of the system Downloads path.
		dir = parent
	}
	p.form.estimatedSpace = p.form.spaceErr == nil && dir != directory
}

func (f *form) lifetime() (time.Duration, error) {
	if f.noExpiry {
		return 0, nil
	}
	minutes, err := strconv.ParseInt(strings.TrimSpace(f.minutes), 10, 64)
	if err != nil || minutes <= 0 || minutes > math.MaxInt64/int64(time.Minute) {
		return 0, errors.New("请输入有效的正整数分钟数。")
	}
	return time.Duration(minutes) * time.Minute, nil
}

func (f *form) fileLimit() (int64, error) {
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

func (f *form) parseLimitMiB() (int64, error) {
	return strconv.ParseInt(strings.TrimSpace(f.maxMiB), 10, 64)
}

func (v View) confirmSession(server *share.Server, lifetime time.Duration, maxBytes int64) {
	p := v.Panel
	f := &p.form
	if server == nil || server != v.Server() {
		v.Toast("服务状态已变更，请查看当前状态")
		return
	}
	if v.Directory == v.Downloads {
		if err := os.MkdirAll(v.Directory, 0o700); err != nil {
			f.issue = "无法打开下载文件夹：" + err.Error()
			return
		}
	}
	path, err := server.OpenReceive(share.ReceiveOptions{
		Key: f.key, Directory: v.Directory, Lifetime: lifetime, MaxBytes: maxBytes, OnStart: v.OnStart,
	})
	if err != nil {
		p.previewSpace(v.Directory, v.Downloads)
		f.issue = "无法开启接收链接：" + err.Error()
		return
	}
	number := p.sessionNumber(path)
	f.open = false
	p.list.ScrollTo(0, ui.Start)
	v.ShowLinks(path, sessionName(number)+" 的链接")
}
