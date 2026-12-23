package tui

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"hakolink/internal/cli"
	"hakolink/internal/share"
)

func pressReceive(m *model, keys ...rune) tea.Cmd {
	var cmd tea.Cmd
	for _, key := range keys {
		_, cmd = m.Update(tea.KeyPressMsg{Code: key})
	}
	return cmd
}

func receiveText(m *model) string {
	return strings.ReplaceAll(ansi.Strip(m.View().Content), "\n", "")
}

func TestRenewExpiredSession(t *testing.T) {
	for _, tc := range []struct {
		key      rune
		lifetime time.Duration
	}{{tea.KeyRight, 30 * time.Minute}, {tea.KeyLeft, 0}} {
		m := newTestReceiver(t, cli.LinkSettings{Lifetime: time.Nanosecond, MaxBytes: 2 << 20, Key: "Keep"})
		time.Sleep(time.Until(m.state.ExpiresAt))
		m.Update(tickMsg{})
		original := m.state
		pressReceive(m, 'o', 'r', tea.KeyLeft)
		if !strings.Contains(receiveText(m), share.ReceiveNoExpiryNotice) || m.state.Status != share.ReceiveExpired {
			t.Fatalf("missing warning before unlimited renewal: %s", receiveText(m))
		}
		pressReceive(m, tea.KeyEscape)
		if !strings.Contains(receiveText(m), "r 续期") || len(m.server.Links(original.LinkPath)) > 0 {
			t.Fatal("cancelling renewal did not leave the link expired")
		}
		pressReceive(m, 'r', tc.key)
		before := time.Now()
		pressReceive(m, tea.KeyEnter)
		if m.state.Status != share.ReceiveOpen || len(m.sessions) != 1 || m.state.LinkPath != original.LinkPath ||
			m.state.MaxBytes != original.MaxBytes || m.state.Directory != original.Directory || pressReceive(m, 'y') == nil {
			t.Fatalf("renewal changed the session or failed to restore the URL: %+v", m.state)
		}
		if tc.lifetime == 0 {
			if !m.state.ExpiresAt.IsZero() || !strings.Contains(receiveText(m), share.ReceiveNoExpiryNotice) {
				t.Fatal("unlimited renewal did not keep the warning visible")
			}
		} else if m.state.ExpiresAt.Before(before.Add(tc.lifetime)) || m.state.ExpiresAt.After(time.Now().Add(tc.lifetime)) {
			t.Fatalf("renewed deadline = %v, want %v from confirmation", m.state.ExpiresAt, tc.lifetime)
		}
	}
}

func TestRemoveLastReceiveSession(t *testing.T) {
	for _, status := range []share.ReceiveSessionStatus{share.ReceiveOpen, share.ReceiveRevoked, share.ReceiveExpired} {
		t.Run(string(status), func(t *testing.T) {
			settings := cli.LinkSettings{Lifetime: time.Hour}
			if status == share.ReceiveExpired {
				settings.Lifetime = time.Nanosecond
			}
			m := newTestReceiver(t, settings)
			path := m.state.LinkPath
			if status == share.ReceiveRevoked {
				pressReceive(m, 'c')
			} else if status == share.ReceiveExpired {
				time.Sleep(time.Until(m.state.ExpiresAt))
			}
			pressReceive(m, 'd')
			if !strings.Contains(receiveText(m), "确认移除") || pressReceive(m, 'y') != nil {
				t.Fatal("removal did not require confirmation or allowed copying a hidden link")
			}
			pressReceive(m, tea.KeyEscape)
			if m.state.Status != status || m.state.LinkPath != path || len(m.server.ReceiveSnapshot()) != 1 {
				t.Fatalf("cancel changed the session: %+v", m.state)
			}
			pressReceive(m, 'd', tea.KeyEnter)
			if m.state.LinkPath != "" || len(m.server.ReceiveSnapshot()) != 0 || len(m.visibleLinks()) != 0 ||
				!strings.Contains(receiveText(m), "暂无接收会话") || strings.Contains(receiveText(m), "本会话接收记录") ||
				pressReceive(m, 'o', 'r', 'd', 'y') != nil {
				t.Fatalf("stale session after removal: %s", receiveText(m))
			}
			pressReceive(m, 'n')
			m.Update(tea.PasteMsg{Content: "30m"})
			m.Update(pressReceive(m, tea.KeyEnter)())
			if m.state.LinkPath == path || m.state.Status != share.ReceiveOpen || len(m.sessions) != 1 {
				t.Fatalf("new session after last removal: %+v", m.state)
			}
		})
	}
}

func TestReopenAndRemoveDuringUpload(t *testing.T) {
	m := newTestReceiver(t, cli.LinkSettings{})
	first := m.state.LinkPath
	paused, resume := context.WithCancel(t.Context())
	defer resume()
	started := make(chan struct{})
	second, err := m.server.OpenReceive(share.ReceiveOptions{
		Directory: m.directory, Lifetime: time.Hour, MaxBytes: 1024,
		OnStart: func(share.ReceivedFile) {
			close(started)
			<-paused.Done()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	third, err := m.server.OpenReceive(share.ReceiveOptions{Directory: m.directory, MaxBytes: 1024})
	if err != nil {
		t.Fatal(err)
	}
	m.Update(tickMsg{})
	pressReceive(m, tea.KeyRight)
	deadline := m.state.ExpiresAt
	url := m.server.Links(second)[0].URL
	result := make(chan error, 1)
	go func() {
		client := http.Client{Timeout: 5 * time.Second}
		resp, err := client.Post(url+"?name=active.txt", "application/octet-stream", strings.NewReader("sample"))
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode != http.StatusCreated {
				err = fmt.Errorf("upload returned %s", resp.Status)
			}
		}
		result <- err
	}()
	select {
	case <-started:
	case err := <-result:
		t.Fatalf("upload finished before admission: %v", err)
	}
	pressReceive(m, 'c', 'r')
	if m.state.Status != share.ReceiveRevoked || !strings.Contains(receiveText(m), "o 重新开启") || pressReceive(m, 'y') != nil {
		t.Fatalf("closed session: %s", receiveText(m))
	}
	pressReceive(m, 'o')
	if m.state.LinkPath != second || !m.state.ExpiresAt.Equal(deadline) || !strings.Contains(receiveText(m), url) ||
		len(m.state.Files) != 1 || m.state.Files[0].Status != share.ReceiveActive {
		t.Fatalf("reopening did not preserve the deadline and upload: %+v", m.state)
	}
	pressReceive(m, 'd', tea.KeyRight, tea.KeyEnter)
	if m.state.LinkPath != first || len(m.server.Links(second)) != 0 || len(m.sessions) != 2 {
		t.Fatalf("removing the middle session selected or removed the wrong row: %+v", m.sessions)
	}
	resume()
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(m.directory, "active.txt")); err != nil || string(data) != "sample" {
		t.Fatalf("accepted upload after removal = %q, %v", data, err)
	}
	m.Update(tickMsg{})
	if len(m.sessions) != 2 || strings.Contains(receiveText(m), "active.txt") {
		t.Fatal("completion restored the removed session or leaked its history")
	}

	pressReceive(m, 'd')
	m.server.RemoveReceive(first)
	// Confirmation can arrive before the next refresh tick.
	pressReceive(m, tea.KeyEnter)
	if m.state.LinkPath != third || len(m.server.Links(third)) == 0 || !strings.Contains(receiveText(m), "操作已取消") {
		t.Fatal("stale confirmation targeted another session")
	}
}
