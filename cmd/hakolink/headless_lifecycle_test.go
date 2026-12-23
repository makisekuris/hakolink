package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestHeadlessOptions(t *testing.T) {
	for _, args := range [][]string{
		{"share", "a", "--no-tui"}, {"--headless", "--bind", "0.0.0.0"},
		{"--json", "--bind", "8.8.8.8"}, {"--bind", "::1"}, {"--bind", "localhost"},
		{"--strict-port", "--port", "0"}, {"--idle-timeout", "2s"}, {"--progress"},
		{"--headless", "--idle-timeout", "0s"}, {"--headless", "--idle-timeout", "-1s"},
	} {
		if opts, err := parseOptions(args); err == nil {
			t.Errorf("accepted %q: %+v", args, opts)
		}
	}
	opts, err := parseOptions([]string{"share", "a", "--json", "--bind", "10.0.0.1", "--strict-port", "--bind", "127.0.0.1", "--progress", "--idle-timeout", "7s"})
	if err != nil || !opts.json || !opts.headless || !opts.progress || !opts.strictPort || opts.idleTimeout != 7*time.Second || len(opts.bind) != 2 ||
		opts.bind[0].Prefix.Addr().String() != "10.0.0.1" || opts.bind[1].Prefix.Addr().String() != "127.0.0.1" {
		t.Fatalf("headless flags = %+v, %v", opts, err)
	}
}

func TestHeadlessPortAndStartupErrors(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	for _, tc := range []struct {
		args   []string
		status int
	}{
		{[]string{"--port", port, "--strict-port"}, 1},
		{[]string{"--bind", "0.0.0.0"}, 2},
		{[]string{"--idle-timeout", "0s"}, 2},
	} {
		p := startCLI(t, "receive", append([]string{"--json", "--dir", t.TempDir()}, tc.args...)...)
		if p.event(t, "error").Error == "" {
			t.Fatalf("no error for %q", tc.args)
		}
		p.wait(t, tc.status)
	}
	p := startCLI(t, "receive", "--json", "--dir", t.TempDir(), "--port", port, "--lifetime", "250ms", "--once")
	if strings.Contains(p.readyURL(t), ":"+port+"/") {
		t.Fatal("occupied port used in ready URL")
	}
	p.event(t, "expired")
	if p.event(t, "stopped").Reason != "expired" {
		t.Fatal("wrong exit reason")
	}
	p.wait(t, 3)
}

func startPartialUpload(t *testing.T, address string) net.Conn {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.DialTimeout("tcp4", u.Host, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := conn.SetDeadline(time.Now().Add(6 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintf(conn, "POST %s?name=partial HTTP/1.1\r\nHost: %s\r\nContent-Type: application/octet-stream\r\nContent-Length: 6\r\n\r\nabc", u.Path, u.Host); err != nil {
		t.Fatal(err)
	}
	return conn
}

func TestHeadlessInterruptedUpload(t *testing.T) {
	for _, action := range []string{"retry", "signal"} {
		t.Run(action, func(t *testing.T) {
			if action == "signal" && runtime.GOOS == "windows" {
				t.Skip("Windows does not support sending Unix signals")
			}
			dir := t.TempDir()
			p := startCLI(t, "receive", "--dir", dir, "--json", "--once")
			address := p.readyURL(t)
			conn := startPartialUpload(t, address)
			start := p.event(t, "upload_started")
			if action == "signal" {
				if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
					t.Fatal(err)
				}
			} else if err := conn.Close(); err != nil {
				t.Fatal(err)
			}
			failed := p.event(t, "upload_failed")
			if failed.TransferID != start.TransferID || failed.Error == "" || failed.SavedPath != "" {
				t.Fatalf("interrupted attempt = %+v, %+v", start, failed)
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) > 0 {
				t.Fatalf("incomplete file left behind: %v, %v", files, err)
			}
			if action == "signal" {
				if p.event(t, "stopped").Reason != "sigterm" {
					t.Fatal("missing signal exit")
				}
				p.wait(t, 143)
				return
			}
			client := http.Client{Timeout: 5 * time.Second}
			resp, err := client.Post(address+"?name=partial", "application/octet-stream", nil)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusCreated {
				t.Fatal(resp.Status)
			}
			retry := p.transfer(t, "upload", 0)
			if retry.TransferID == failed.TransferID || retry.SavedPath == "" {
				t.Fatalf("empty retry = %+v", retry)
			}
			p.event(t, "stopped")
			p.wait(t, 0)
		})
	}
}

func TestHeadlessGroupOnce(t *testing.T) {
	root := t.TempDir()
	publicationFile(t, root, "a")
	publicationFile(t, root, "nested/b")
	p := startCLI(t, "share", root, "--json", "--once", "--qr")
	ready := p.event(t, "ready")
	if len(ready.URLs) != 1 || !strings.Contains(ready.URLs[0], "/g/") {
		t.Fatalf("group URLs = %v", ready.URLs)
	}
	address := ready.URLs[0]
	page := getPublication(t, address, http.StatusOK)
	members := regexp.MustCompile(`/files/[a-zA-Z0-9_-]+`).FindAllString(page, -1)
	if len(members) != 2 {
		t.Fatalf("group members = %v", members)
	}
	want := map[string]bool{"a": true, "nested/b": true}
	for _, member := range members {
		body := getPublication(t, address+member, http.StatusOK)
		if !want[body] {
			t.Fatalf("unexpected file %q", body)
		}
		delete(want, body)
		p.transfer(t, "download", len(body))
	}
	if p.event(t, "stopped").Reason != "completed" {
		t.Fatal("missing group completion")
	}
	p.wait(t, 0)
	if p.stderr.Len() == 0 || strings.Contains(p.stderr.String(), "\x1b") {
		t.Fatal("expected plain QR output on stderr")
	}
}

func TestHeadlessExpiryDrainsUpload(t *testing.T) {
	p := startCLI(t, "receive", "--dir", t.TempDir(), "--json", "--progress", "--lifetime", "1350ms", "--idle-timeout", "450ms", "--once")
	conn := startPartialUpload(t, p.readyURL(t))
	start := p.event(t, "upload_started")
	var progress bool
	for {
		e := p.event(t, "")
		if e.Event == "expired" {
			break
		}
		if e.Event != "upload_progress" || e.TransferID != start.TransferID || e.TotalBytes != 6 {
			t.Fatalf("unexpected event: %+v", e)
		}
		progress = progress || e.Bytes == 3
	}
	if !progress {
		t.Fatal("no partial progress before expiry")
	}
	if _, err := io.WriteString(conn, "def"); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != 201 || !strings.Contains(string(data), `"sizeBytes":6`) {
		t.Fatalf("incomplete receipt: %s, %q, %v", response.Status, data, err)
	}
	for {
		e := p.event(t, "")
		if e.Event == "upload_progress" {
			continue
		}
		if e.Event != "upload_completed" || e.TransferID != start.TransferID || e.Bytes != 6 {
			t.Fatalf("final upload = %+v", e)
		}
		break
	}
	p.event(t, "stopped")
	p.wait(t, 0)
}

func TestHeadlessConcurrentDownloads(t *testing.T) {
	const count = 32
	path := publicationFile(t, t.TempDir(), "x")
	p := startCLI(t, "share", path, "--json", "--max-downloads", strconv.Itoa(count))
	address := p.readyURL(t)
	result := make(chan error, count)
	client := http.Client{Timeout: 5 * time.Second}
	for range count {
		go func() {
			resp, err := client.Get(address)
			if err == nil {
				var body []byte
				body, err = io.ReadAll(resp.Body)
				resp.Body.Close()
				if err == nil && string(body) != "x" {
					err = fmt.Errorf("unexpected download %d: %q", resp.StatusCode, body)
				}
			}
			result <- err
		}()
	}
	for range count {
		if err := <-result; err != nil {
			t.Fatal(err)
		}
	}
	seen := map[string]string{}
	for range count * 2 {
		e := p.event(t, "")
		last := seen[e.TransferID]
		if e.TransferID == "" || !((last == "" && e.Event == "download_started") ||
			(last == "download_started" && e.Event == "download_completed" && e.Bytes == 1)) {
			t.Fatalf("unexpected event after %q: %+v", last, e)
		}
		seen[e.TransferID] = e.Event
	}
	if len(seen) != count || p.event(t, "stopped").Reason != "limit" {
		t.Fatalf("unexpected download history: %v", seen)
	}
	p.wait(t, 0)
}
