package receive

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/uitest"
	"hakolink/internal/share"
)

func TestRenewExpiredReceiveRow(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		server := &share.Server{}
		path, err := server.OpenReceive(share.ReceiveOptions{Directory: dir, Key: "Ab09", MaxBytes: 10, Lifetime: time.Minute})
		if err != nil {
			t.Fatal(err)
		}
		var toast string
		view := View{
			Panel: &Panel{}, Server: func() *share.Server { return server },
			Toast: func(message string) { toast = message },
		}
		v := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(components.Theme(c.Theme()))
			view.List(c, server.ReceiveSnapshot())
			view.Dialogs(c)
		}, 550, 420)
		click := func(label string) {
			t.Helper()
			if err := v.Click(label); err != nil {
				t.Fatal(err)
			}
		}
		const toggle = "接收会话 1 · 接收链接"
		const renew = "续期，接收会话 1"
		time.Sleep(time.Minute)
		v.Frame()
		if _, ok := v.Access(toggle); ok || !v.HasText("已过期") {
			t.Fatalf("expired session controls: %v", v.Texts())
		}
		click(renew)
		for _, label := range []string{"10 分钟", "30 分钟", "1 小时", "1 天", "不失效"} {
			if _, ok := v.AccessByRole(ui.RoleMenuItem, label); !ok {
				t.Fatalf("missing renewal option %q: %v", label, v.Texts())
			}
		}
		for _, theme := range []*ui.Theme{components.Theme(ui.LightTheme()), components.Theme(ui.DarkTheme())} {
			v.SetDark(theme.Dark)
			option, _ := v.AccessByRole(ui.RoleMenuItem, "不失效")
			hint, ok := v.Find("需手动关闭")
			if option.Description != "需手动关闭" || !ok || !uitest.ContainsInk(v, hint, theme.Danger.Mix(theme.Text, .35)) {
				t.Fatalf("dark=%t: manual-close hint missing from renewal option: %+v", theme.Dark, option)
			}
		}
		click("30 分钟")
		first := server.ReceiveSnapshot()[0]
		if first.LinkPath != path || first.Status != share.ReceiveOpen || !first.ExpiresAt.Equal(time.Now().Add(30*time.Minute)) || !v.Focused(toggle) {
			t.Fatalf("timed renewal: %+v, switch focused %t", first, v.Focused(toggle))
		}
		time.Sleep(30 * time.Minute)
		v.Advance(30 * time.Minute)
		v.Frame()
		click(renew)
		click("不失效")
		unlimited := server.ReceiveSnapshot()[0]
		if !unlimited.ExpiresAt.IsZero() || unlimited.Status != share.ReceiveOpen || unlimited.LinkPath != path || !v.HasText("不失效") ||
			toast != "接收会话 1 已续期，原链接不会自动失效" {
			t.Fatalf("unlimited renewal: %+v, %v", unlimited, v.Texts())
		}
		click(toggle)
		if !v.HasText("原设为不失效") || !v.HasText("已关闭") {
			t.Fatalf("closing the renewed link: %v", v.Texts())
		}
		click(toggle)
		if !v.HasText("不失效") || !v.HasText("接收中") {
			t.Fatalf("reopening the renewed link: %v", v.Texts())
		}
	})
}

func TestReceiveDeadlineCalendar(t *testing.T) {
	zone := time.FixedZone("UTC+8", 8*60*60)
	now := time.Date(2026, 12, 31, 23, 40, 0, 0, zone)
	for _, tc := range []struct {
		after time.Duration
		want  string
	}{
		{10 * time.Minute, "今天 23:50"}, {30 * time.Minute, "明天 00:10"}, {48 * time.Hour, "2027-01-02 23:40"},
	} {
		if got := localMinute(now.Add(tc.after).UTC(), now); got != tc.want {
			t.Errorf("after %s: got %q, want %q", tc.after, got, tc.want)
		}
	}
}

func TestReceiveStatusStaysBesideDeadlineForEachSession(t *testing.T) {
	server := &share.Server{}
	soon := time.Now().Add(time.Hour)
	sessions := []share.ReceiveSession{
		{LinkPath: "/r/Ab09", Status: share.ReceiveOpen, MaxBytes: 10 << 30, ExpiresAt: soon},
		{LinkPath: "/r/Xy78", Status: share.ReceiveOpen, MaxBytes: 10 << 30},
	}
	view := View{Panel: &Panel{}, Server: func() *share.Server { return server }}
	v := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(components.Theme(c.Theme()))
		ui.Column(c).Fill().Padding(0, 24).Children(func() { view.List(c, sessions) })
	}, 550, 420)
	for _, dark := range []bool{false, true} {
		v.SetDark(dark)
		var states []ui.Rect
		for _, node := range v.AccessAll() {
			if node.Role == ui.RoleStatus && node.Name == "接收中" {
				states = append(states, node.Bounds)
			}
		}
		if got := len(states); got != len(sessions) {
			t.Fatalf("dark=%v: got %d open session labels for %d sessions", dark, got, len(sessions))
		}
		for i, deadline := range []string{localMinute(soon, time.Now()) + " 到期", "不失效"} {
			when, ok := v.Find(deadline)
			state := states[i]
			if !ok || when.X+when.W >= state.X || when.Y != state.Y {
				t.Fatalf("dark=%v: deadline %v and status %v", dark, when, state)
			}
		}
	}
}
