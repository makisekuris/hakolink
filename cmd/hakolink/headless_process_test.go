package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/v2"
	"flag"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Reuse the test binary so the child has the same build and race settings.
func TestHeadlessCLIHelper(t *testing.T) {
	if os.Getenv("HAKOLINK_TEST_CLI") == "1" {
		os.Exit(run(flag.Args(), os.Stdin, os.Stdout, os.Stderr))
	}
}

type cliProcess struct {
	cmd    *exec.Cmd
	stdout *bufio.Reader
	stderr bytes.Buffer
}

func startCLI(t *testing.T, command string, args ...string) *cliProcess {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	flags := []string{"-test.run=^TestHeadlessCLIHelper$", "--", command, "--bind", "127.0.0.1", "--port", "0"}
	cmd := exec.CommandContext(ctx, exe, append(flags, args...)...)
	cmd.Dir = t.TempDir()
	cmd.Env = append(cmd.Environ(), "HAKOLINK_TEST_CLI=1", "HOME="+cmd.Dir, "XDG_CONFIG_HOME="+cmd.Dir, "XDG_DATA_HOME="+cmd.Dir)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	p := &cliProcess{cmd: cmd, stdout: bufio.NewReader(out)}
	cmd.Stderr = &p.stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			cancel()
			t.Logf("child process during cleanup: %v", cmd.Wait())
		}
		if t.Failed() {
			t.Logf("stderr: %s", &p.stderr)
		}
	})
	return p
}

func (p *cliProcess) wait(t *testing.T, want int) {
	t.Helper()
	if line, err := p.stdout.ReadString('\n'); err != io.EOF || line != "" {
		t.Fatalf("expected end of stdout, got %q, %v", line, err)
	}
	err := p.cmd.Wait()
	if p.cmd.ProcessState.ExitCode() != want || (want == 0 && err != nil) {
		t.Fatalf("process exited with %v, want status %d", err, want)
	}
}

type cliEvent struct {
	Reason     string   `json:"reason"`
	Error      string   `json:"error"`
	TotalBytes int64    `json:"totalBytes"`
	Event      string   `json:"event"`
	URLs       []string `json:"urls"`
	TransferID string   `json:"transferId"`
	SavedPath  string   `json:"savedPath"`
	Bytes      int64    `json:"bytes"`
}

func (p *cliProcess) event(t *testing.T, want string) cliEvent {
	t.Helper()
	line, err := p.stdout.ReadBytes('\n')
	if err != nil {
		t.Fatalf("reading %s: %v, got %q", want, err, line)
	}
	var event cliEvent
	if err := json.Unmarshal(line, &event); err != nil || (want != "" && event.Event != want) {
		t.Fatalf("expected %s, got %q, %v", want, line, err)
	}
	return event
}

func (p *cliProcess) readyURL(t *testing.T) string {
	t.Helper()
	urls := p.event(t, "ready").URLs
	if len(urls) != 1 || !regexp.MustCompile(`^http://127\.0\.0\.1:[1-9][0-9]*/[rs]/[a-zA-Z0-9_-]+$`).MatchString(urls[0]) {
		t.Fatalf("ready urls = %q, want one loopback URL", urls)
	}
	return urls[0]
}

func (p *cliProcess) transfer(t *testing.T, direction string, size int) cliEvent {
	t.Helper()
	start := p.event(t, direction+"_started")
	end := p.event(t, direction+"_completed")
	if start.TransferID == "" || end.TransferID != start.TransferID || end.Bytes != int64(size) {
		t.Fatalf("expected %d bytes with matching transfer IDs, got %+v and %+v", size, start, end)
	}
	return end
}

func TestHeadlessShareProcess(t *testing.T) {
	const name = "report.txt"
	path := publicationFile(t, t.TempDir(), name)
	for _, tc := range []struct {
		name      string
		downloads int
		signal    os.Signal
		exit      int
	}{
		{"once", 1, nil, 0},
		{"SIGINT when idle", 0, os.Interrupt, 130},
		{"SIGTERM after repeated downloads", 2, syscall.SIGTERM, 143},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.signal != nil && runtime.GOOS == "windows" {
				t.Skip("Windows does not support sending Unix signals")
			}
			args := []string{path, "--json"}
			if tc.signal == nil {
				args = append(args, "--once")
			}
			p := startCLI(t, "share", args...)
			link := p.readyURL(t)
			var previous string
			for range tc.downloads {
				if body := getPublication(t, link, http.StatusOK); body != name {
					t.Fatalf("download = %q, want %q", body, name)
				}
				event := p.transfer(t, "download", len(name))
				if event.TransferID == previous {
					t.Fatalf("reused transferId %q", previous)
				}
				previous = event.TransferID
			}
			if tc.signal != nil {
				if err := p.cmd.Process.Signal(tc.signal); err != nil {
					t.Fatal(err)
				}
			}
			p.event(t, "stopped")
			p.wait(t, tc.exit)
		})
	}
}

func TestHeadlessReceiveOnceProcess(t *testing.T) {
	const name, data = "note.txt", "small upload"
	dir := t.TempDir()
	original := publicationFile(t, dir, name) // Force a different saved name.
	p := startCLI(t, "receive", "--json", "--once", "--dir", dir)
	client := http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post(p.readyURL(t)+"?name="+name, "application/octet-stream", strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("upload returned %s, %q, %v", resp.Status, body, err)
	}
	var receipt struct {
		Name string `json:"name"`
		Size int64  `json:"sizeBytes"`
	}
	if err := json.Unmarshal(body, &receipt); err != nil || !filepath.IsLocal(receipt.Name) || receipt.Size != int64(len(data)) {
		t.Fatalf("upload receipt = %q, %v", body, err)
	}
	end := p.transfer(t, "upload", len(data))
	p.event(t, "stopped")
	p.wait(t, 0)
	if end.SavedPath == original || end.SavedPath != filepath.Join(dir, receipt.Name) {
		t.Fatalf("savedPath = %q, receipt = %+v", end.SavedPath, receipt)
	}
	if saved, err := os.ReadFile(end.SavedPath); err != nil || string(saved) != data {
		t.Fatalf("saved contents = %q, %v", saved, err)
	}
}

func TestHeadlessPlainIdleTimeoutProcess(t *testing.T) {
	start := time.Now()
	p := startCLI(t, "receive", "--headless", "--dir", t.TempDir(), "--key", "aB09", "--idle-timeout", "0.5s")
	line, err := p.stdout.ReadString('\n')
	if err != nil || !regexp.MustCompile(`^http://127\.0\.0\.1:[1-9][0-9]*/r/aB09\n$`).MatchString(line) {
		t.Fatalf("expected one plain receive URL, got %q, %v", line, err)
	}
	p.wait(t, 3)
	if elapsed := time.Since(start); elapsed < 500*time.Millisecond {
		t.Fatalf("idle timeout after %v, want at least 0.5s", elapsed)
	}
	if !strings.Contains(p.stderr.String(), "空闲超时") {
		t.Fatal("missing idle timeout log on stderr")
	}
}
