// Package cli shares receive settings between interactive and headless commands.
package cli

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"hakolink/internal/share"
)

const AutoMaxMiB = "auto"

// LinkSettings holds the settings for one receive link.
type LinkSettings struct {
	Lifetime time.Duration
	MaxBytes int64 // Zero selects the default for the destination's available space.
	Key      string
}

func ParseLinkSettings(lifetime, maxMiB, key string) (LinkSettings, error) {
	var settings LinkSettings
	if value := strings.TrimSpace(lifetime); value != "never" {
		duration, err := time.ParseDuration(value)
		if err != nil || duration <= 0 {
			return LinkSettings{}, fmt.Errorf("有效期需要正时长（例如 30m）或 never，收到 %q", lifetime)
		}
		settings.Lifetime = duration
	}
	limit, err := ParseMaxMiB(maxMiB)
	if err != nil {
		return LinkSettings{}, err
	}
	settings.MaxBytes = limit
	if err := share.ValidateReceiveKey(key); err != nil {
		return LinkSettings{}, err
	}
	settings.Key = key
	return settings, nil
}

func ParseMaxMiB(value string) (int64, error) {
	value = strings.TrimSpace(value)
	if value == AutoMaxMiB {
		return 0, nil
	}
	size, err := strconv.ParseInt(value, 10, 64)
	if err != nil || size <= 0 || size > math.MaxInt64>>20 {
		return 0, fmt.Errorf("单文件上限需要正整数 MiB 或 auto，收到 %q", value)
	}
	return size << 20, nil
}

func FileLimit(maxBytes int64, space share.ReceiveSpace) (int64, error) {
	if maxBytes != 0 {
		return maxBytes, nil
	}
	if space.Available == 0 {
		return 0, errors.New("接收目录所在磁盘没有可用空间")
	}
	return space.DefaultFileBytes(), nil
}

// Open checks capacity at creation so the auto limit follows current free space.
func (settings LinkSettings) Open(server *share.Server, directory string, once bool) (string, share.ReceiveSpace, error) {
	space, err := share.ReceiveDirectorySpace(directory)
	if err != nil {
		return "", space, err
	}
	limit, err := FileLimit(settings.MaxBytes, space)
	if err != nil {
		return "", space, err
	}
	path, err := server.OpenReceive(share.ReceiveOptions{
		Directory: directory, Lifetime: settings.Lifetime, MaxBytes: limit, Key: settings.Key, Once: once,
	})
	return path, space, err
}
