package tui

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"lanshare/internal/share"
)

const AutoMaxMiB = "auto"

// LinkSettings holds the settings for one receive link.
type LinkSettings struct {
	lifetime time.Duration
	maxBytes int64 // Zero selects the default for the destination's available space.
	key      string
}

func ParseLinkSettings(lifetime, maxMiB, key string) (LinkSettings, error) {
	var settings LinkSettings
	if value := strings.TrimSpace(lifetime); value != "never" {
		duration, err := time.ParseDuration(value)
		if err != nil || duration <= 0 {
			return LinkSettings{}, fmt.Errorf("有效期需要正时长（例如 30m）或 never，收到 %q", lifetime)
		}
		settings.lifetime = duration
	}
	limit, err := parseMaxMiB(maxMiB)
	if err != nil {
		return LinkSettings{}, err
	}
	settings.maxBytes = limit
	if err := share.ValidateReceiveKey(key); err != nil {
		return LinkSettings{}, err
	}
	settings.key = key
	return settings, nil
}

func parseMaxMiB(value string) (int64, error) {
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

func fileLimit(maxBytes int64, space share.ReceiveSpace) (int64, error) {
	if maxBytes != 0 {
		return maxBytes, nil
	}
	if space.Available == 0 {
		return 0, errors.New("接收目录所在磁盘没有可用空间")
	}
	return min(share.ReceiveDefaultMaxBytes, space.MaxFileBytes()), nil
}

type openedMsg struct {
	space    share.ReceiveSpace
	settings LinkSettings
	err      error
}

func openLink(server *share.Server, directory string, settings LinkSettings) openedMsg {
	space, err := share.ReceiveDirectorySpace(directory)
	if err != nil {
		return openedMsg{err: err}
	}
	limit, err := fileLimit(settings.maxBytes, space)
	if err == nil {
		_, err = server.OpenReceive(share.ReceiveOptions{
			Directory: directory, Lifetime: settings.lifetime, MaxBytes: limit, Key: settings.key,
		})
	}
	return openedMsg{space: space, settings: settings, err: err}
}
