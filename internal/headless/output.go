package headless

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

type Output struct {
	Stdout, Stderr io.Writer
	JSON, QR       bool
}

// Write reserves stdout for URLs or JSON Lines. An optional QR code for the
// first URL always goes to stderr, including in JSON mode.
func (o Output) Write(e Event) error {
	var code string
	if e.Event == "ready" {
		if len(e.URLs) == 0 {
			return errors.New("没有可用的链接")
		}
		if o.QR {
			var err error
			code, err = transferfmt.TerminalQR(e.URLs[0])
			if err != nil {
				return fmt.Errorf("无法生成二维码（%w）", err)
			}
		}
		if !o.JSON {
			if _, err := fmt.Fprintln(o.Stdout, strings.Join(e.URLs, "\n")); err != nil {
				return err
			}
		}
	}
	if o.JSON {
		if err := json.NewEncoder(o.Stdout).Encode(e); err != nil {
			return err
		}
	} else {
		line := transferfmt.TerminalText(e.logLine())
		if _, err := fmt.Fprintln(o.Stderr, time.Now().Format(time.TimeOnly), line); err != nil {
			return err
		}
	}
	if code != "" {
		_, err := io.WriteString(o.Stderr, code)
		return err
	}
	return nil
}

var transferLabels = map[string]string{
	"download_started":   "开始下载",
	"download_progress":  "下载中",
	"download_completed": "下载响应已发送",
	"download_failed":    "下载失败",
	"upload_started":     "开始上传",
	"upload_progress":    "上传中",
	"upload_completed":   "上传完成",
	"upload_failed":      "上传失败",
}

var stopReasons = map[string]string{
	"completed":    "传输完成",
	"limit":        "已达到下载上限",
	"expired":      "链接已到期",
	"idle_timeout": "空闲超时",
	"sigint":       "收到 SIGINT",
	"sigterm":      "收到 SIGTERM",
}

func (e Event) logLine() string {
	switch e.Event {
	case "ready":
		return e.readyLine()
	case "expired":
		return "链接已到期，不再接受新的传输。"
	case "error":
		return "错误  " + e.Error
	case "stopped":
		return "已停止  " + stopReasons[e.Reason]
	}
	parts := []string{transferLabels[e.Event], "#" + e.TransferID, e.IP, e.File}
	if e.Bytes != nil {
		if e.TotalBytes == nil {
			parts = append(parts, transferfmt.ByteSize(*e.Bytes))
		} else {
			label, _ := transferfmt.ProgressLabel(*e.Bytes, *e.TotalBytes)
			parts = append(parts, label)
		}
	}
	if e.SavedPath != "" {
		parts = append(parts, "已存入 "+e.SavedPath)
	}
	if e.Error != "" {
		parts = append(parts, e.Error)
	}
	return strings.Join(parts, "  ")
}

func (e Event) readyLine() string {
	mode, limit := "共享", "不限下载次数"
	if e.Mode == "receive" {
		mode, limit = "接收", "单文件上限 "+transferfmt.ByteSize(uint64(e.MaxBytes))
	} else if e.MaxDownloads == 1 {
		limit = "每个文件可完整发送 1 次"
	} else if e.MaxDownloads > 1 {
		limit = fmt.Sprintf("每个文件最多接受 %d 次下载请求", e.MaxDownloads)
	}
	deadline := "不自动失效"
	if !e.ExpiresAt.IsZero() {
		deadline = transferfmt.LocalDateTime(e.ExpiresAt) + " 到期"
	} else if e.Mode == "receive" {
		deadline = share.ReceiveNoExpiryNotice
	}
	return fmt.Sprintf("%s已启动  端口 %d  %s  %s", mode, e.Port, limit, deadline)
}
