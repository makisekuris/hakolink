package tui

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"hakolink/internal/cli"
	"hakolink/internal/downloadview"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func TestShareOnceWaitsForEveryFile(t *testing.T) {
	server, store := newTestServer(t)
	for _, name := range []string{"one.txt", "two.txt"} {
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, []byte("example"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := server.ShareWithLimits(path, history.ShareLimits{LifetimeHours: 1, MaxRequests: 1}); err != nil {
			t.Fatal(err)
		}
	}
	group, err := store.CreateGroup("reports", store.Files())
	if err != nil {
		t.Fatal(err)
	}
	path := share.GroupLinkPath(group)
	url := server.Links(path)[0].URL
	m := NewShare(server, store, path, nil, true, true).(*shareModel)
	text := func() string { return ansi.Strip(m.View().Content) }
	if !strings.Contains(text(), "v/Esc") || m.qr.url != url {
		t.Fatalf("initial QR: %s", text())
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if !strings.Contains(text(), "分组链接  ·  reports") || !strings.Contains(text(), "到期") || !strings.Contains(text(), "剩余 1/1") {
		t.Fatalf("group header: %s", text())
	}
	if _, cmd := m.Update(tea.KeyPressMsg{Code: 'y'}); cmd == nil || cmd() != tea.SetClipboard(url)() {
		t.Fatal("did not copy group link")
	}
	client := http.Client{Timeout: 3 * time.Second}
	for i, file := range store.Files() {
		response, err := client.Get(url + "/files/" + file.Membership.EntryKey)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil || string(data) != "example" {
			t.Fatalf("member returned %q, %v", data, err)
		}
		deadline := time.Now().Add(3 * time.Second)
		for {
			_, cmd := m.Update(tickMsg{})
			if m.completed == i+1 && m.active == 0 {
				if i == 0 && (len(m.links) == 0 || !strings.Contains(text(), "已完整发送 1/2")) {
					t.Fatalf("group closed early: %s", text())
				}
				if i == 1 {
					if _, quit := cmd().(tea.QuitMsg); !quit {
						t.Fatal("did not quit after both downloads")
					}
					if len(m.links) != 0 || strings.Contains(text(), url) {
						t.Fatal("stale group URL after completion")
					}
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("waiting for completion: %s", text())
			}
			time.Sleep(time.Millisecond)
		}
		if strings.Count(text(), "已发送完整文件") != i+1 || !strings.Contains(text(), "127.0.0.1") || !strings.Contains(text(), "7 B / 7 B  100%") {
			t.Fatalf("missing connection history: %s", text())
		}
	}
}

func TestQRClosesWithLink(t *testing.T) {
	server, store := newTestServer(t)
	path := filepath.Join(t.TempDir(), "example")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	file, err := server.Share(path)
	if err != nil {
		t.Fatal(err)
	}
	m := NewShare(server, store, file.LinkPath, nil, false, false).(*shareModel)
	m.Update(tea.KeyPressMsg{Code: 'v'})
	if !m.showQR || !strings.Contains(m.View().Content, "仅本机可用") {
		t.Fatal("no QR for selected address")
	}
	if err := server.Revoke(file.ID); err != nil {
		t.Fatal(err)
	}
	m.Update(tickMsg{})
	if m.showQR || strings.Contains(m.View().Content, file.LinkPath) {
		t.Fatal("revoked link still visible")
	}

	receiver := newTestReceiver(t, cli.LinkSettings{})
	pressReceive(receiver, 'v', 'd')
	if !receiver.showQR || receiver.prompt != nil {
		t.Fatal("QR should hide session actions")
	}
	receiver.server.CloseReceive(receiver.state.LinkPath)
	receiver.Update(tickMsg{})
	if receiver.showQR || !strings.Contains(receiveText(receiver), "已关闭") {
		t.Fatal("inactive QR still visible")
	}
}

func TestShareLiveResumeProgress(t *testing.T) {
	at := time.Now()
	meta := history.File{Size: 100}
	previous := history.Attempt{StartedAt: at.Add(-time.Minute), EndedAt: at, IP: "192.168.1.1", Status: history.Interrupted}
	record := history.Download{ID: "same", File: meta, CoveredBytes: 40, Attempts: []history.Attempt{previous}}
	live := share.Share{File: meta, Active: []share.Transfer{{DownloadID: "same", Offset: 30, BytesSent: 20, StartedAt: at}}}
	rows := rows{width: 100}
	for _, row := range downloadview.Connections(live, []history.Download{record}) {
		addConnection(&rows, row.Details())
	}
	text := ansi.Strip(strings.Join(rows.lines, "\n"))
	if !strings.Contains(text, "续传中  192.168.1.1") || !strings.Contains(text, "[#####-----] 50 B / 100 B  50%") || len(rows.lines) != 2 {
		t.Fatalf("resume counted overlapping bytes or connections twice: %s", text)
	}
}
