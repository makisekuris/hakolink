package headless

import (
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

func TestOutputPlain(t *testing.T) {
	var stdout, stderr strings.Builder
	out := Output{Stdout: &stdout, Stderr: &stderr}
	urls := []string{"http://10.0.0.1:8765/g/abc", "http://127.0.0.1:8765/g/abc"}
	deadline := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	sent, total := uint64(512), uint64(1024)
	for _, tc := range []struct {
		e    Event
		want []string
	}{
		{Event{Event: "ready", Mode: "share", Port: 8765, URLs: urls, MaxDownloads: 3, ExpiresAt: deadline},
			[]string{"共享已启动", "端口 8765", "3 次下载请求", "2026-12-21 10:00:00 到期"}},
		{Event{Event: "download_started", TransferID: "a", IP: "10.0.0.2", File: "计划.pdf"},
			[]string{"开始下载", "#a", "10.0.0.2", "计划.pdf"}},
		{Event{Event: "download_progress", TransferID: "a", Bytes: &sent, TotalBytes: &total},
			[]string{"下载中", "512 B / 1.0 KiB", "50%"}},
		{Event{Event: "download_completed", TransferID: "a", Bytes: &total},
			[]string{"已发送", "1.0 KiB"}},
		{Event{Event: "download_failed", TransferID: "b", Error: "客户端断开"},
			[]string{"下载失败", "客户端断开"}},
		{Event{Event: "expired"}, []string{"已到期"}},
		{Event{Event: "error", Error: "磁盘已满"}, []string{"错误", "磁盘已满"}},
		{Event{Event: "stopped", Reason: "idle_timeout"}, []string{"已停止", "空闲超时"}},
	} {
		stderr.Reset()
		if err := out.Write(tc.e); err != nil {
			t.Fatal(err)
		}
		line := stderr.String()
		for _, want := range tc.want {
			if !strings.Contains(line, want) {
				t.Errorf("%s missing %q in %q", tc.e.Event, want, line)
			}
		}
		stamp, _, _ := strings.Cut(line, " ")
		if _, err := time.Parse(time.TimeOnly, stamp); err != nil {
			t.Errorf("invalid timestamp in %q", line)
		}
	}
	if want := strings.Join(urls, "\n") + "\n"; stdout.String() != want {
		t.Errorf("stdout = %q, want %q", &stdout, want)
	}
}

func TestOutputReceive(t *testing.T) {
	var stderr strings.Builder
	out := Output{Stdout: io.Discard, Stderr: &stderr}
	zero, sent := uint64(0), uint64(4096)
	for _, e := range []Event{
		{Event: "ready", Mode: "receive", URLs: []string{"http://10.0.0.1/r/abcd"}, Port: 80, MaxBytes: 2 << 20},
		{Event: "upload_started", File: "bad\nname\r\x1b[2J\u202e.txt", IP: "10.0.0.2"},
		{Event: "upload_progress", Bytes: &sent},
		{Event: "upload_failed", Error: "磁盘\u2028错误\u2029\x1b]52;c;data\a"},
		{Event: "upload_completed", Bytes: &zero, TotalBytes: &zero, SavedPath: "/desk/\t/计划.pdf"},
	} {
		if err := out.Write(e); err != nil {
			t.Fatal(err)
		}
	}
	log := stderr.String()
	if strings.ContainsAny(log, "\r\x1b\u202e\u2028\u2029\a\t") || strings.Count(log, "\n") != 5 {
		t.Fatalf("unsafe log text: %q", log)
	}
	for _, want := range []string{"接收已启动", "2.0 MiB", share.ReceiveNoExpiryNotice, "开始上传", "上传中", "4.0 KiB",
		"上传失败", "磁盘", "上传完成", "0 B / 0 B  100%", "/计划.pdf"} {
		if !strings.Contains(log, want) {
			t.Errorf("missing %q in %q", want, log)
		}
	}
}

func TestOutputJSONLines(t *testing.T) {
	var stdout, stderr strings.Builder
	out := Output{Stdout: &stdout, Stderr: &stderr, JSON: true}
	zero := uint64(0)
	events := []Event{
		{Event: "ready", Mode: "receive", URLs: []string{"http://10.0.0.1/r/abcd"}, Port: 80, MaxBytes: 1024},
		{Event: "upload_started", TransferID: "2", File: "x\n\x1b[31my", Bytes: &zero},
		{Event: "upload_completed", TransferID: "2", Bytes: &zero, TotalBytes: &zero, SavedPath: "/inbox/empty"},
		{Event: "stopped", Reason: "completed"},
	}
	for _, e := range events {
		if err := out.Write(e); err != nil {
			t.Fatal(err)
		}
	}
	lines := strings.Split(stdout.String(), "\n")
	if stderr.Len() != 0 || strings.Contains(stdout.String(), "\x1b") || len(lines) != len(events)+1 || lines[len(events)] != "" {
		t.Fatalf("stdout = %q, stderr = %q", &stdout, &stderr)
	}
	if strings.Contains(lines[0], "expiresAt") || strings.Contains(lines[1], "totalBytes") {
		t.Fatalf("absent fields emitted in %q", &stdout)
	}
	for i, want := range events {
		var got Event
		if err := json.Unmarshal([]byte(lines[i]), &got); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("event %d: %q, %v, want %+v", i, lines[i], err, want)
		}
	}
}

func TestOutputQR(t *testing.T) {
	e := Event{Event: "ready", Mode: "share", URLs: []string{"http://10.0.0.1/s/abc", "http://127.0.0.1/s/abc"}, Port: 80}
	code, err := transferfmt.TerminalQR(e.URLs[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, asJSON := range []bool{false, true} {
		var stdout, stderr strings.Builder
		out := Output{Stdout: &stdout, Stderr: &stderr, JSON: asJSON, QR: true}
		if err := out.Write(e); err != nil {
			t.Fatal(err)
		}
		if strings.ContainsAny(stdout.String()+stderr.String(), "\x1b") || !strings.HasSuffix(stderr.String(), code) {
			t.Fatalf("unexpected QR output %q, %q", &stdout, &stderr)
		}
		if asJSON {
			if stderr.String() != code || !json.Valid([]byte(stdout.String())) {
				t.Errorf("QR mixed with JSON or other logs: %q, %q", &stdout, &stderr)
			}
		} else if stdout.String() != strings.Join(e.URLs, "\n")+"\n" || strings.Count(stderr.String(), code) != 1 {
			t.Errorf("unexpected plain output %q, %q", &stdout, &stderr)
		}
	}
}

func TestOutputErrors(t *testing.T) {
	reader, broken := io.Pipe()
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	e := Event{Event: "ready", Mode: "share", URLs: []string{"http://10.0.0.1/s/abc"}}
	for _, out := range []Output{
		{Stdout: broken, Stderr: io.Discard},
		{Stdout: io.Discard, Stderr: broken},
		{Stdout: broken, Stderr: io.Discard, JSON: true},
		{Stdout: io.Discard, Stderr: broken, JSON: true, QR: true},
	} {
		if err := out.Write(e); !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("closed pipe: %v", err)
		}
	}
	var stdout strings.Builder
	out := Output{Stdout: &stdout, Stderr: io.Discard, QR: true}
	for _, urls := range [][]string{nil, {strings.Repeat("x", 4000)}} {
		e.URLs = urls
		if err := out.Write(e); err == nil || stdout.Len() != 0 {
			t.Error("a missing or unencodable URL should fail before publishing the link")
		}
	}
}
