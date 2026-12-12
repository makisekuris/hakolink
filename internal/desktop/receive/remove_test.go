package receive

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/share"
)

func TestArchivedRemovalDoesNotAffectReusedLivePath(t *testing.T) {
	directory := t.TempDir()
	server := &share.Server{}
	path, err := server.OpenReceive(share.ReceiveOptions{Directory: directory, Key: "Ab09", MaxBytes: 10})
	if err != nil {
		t.Fatal(err)
	}
	panel := &Panel{}
	current := server
	view := View{Panel: panel, Server: func() *share.Server { return current }}
	v := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(components.Theme(c.Theme()))
		view.List(c, current.ReceiveSnapshot())
		view.Dialogs(c)
	}, 550, 420)
	if err := v.Click("从列表删除 接收会话 1"); err != nil {
		t.Fatal(err)
	}
	stale := panel.removal
	if err := v.Click("取消"); err != nil {
		t.Fatal(err)
	}
	server.CloseReceive(path)
	panel.ServerStopped(server.ReceiveSnapshot())

	current = &share.Server{}
	if got, err := current.OpenReceive(share.ReceiveOptions{Directory: directory, Key: "Ab09", MaxBytes: 10}); err != nil || got != path {
		t.Fatalf("reopened receive path = %q, %v; want %q", got, err, path)
	}
	v.Frame()
	stale.open = true
	panel.removal = stale
	view.confirmRemoval()
	if got := current.ReceiveSnapshot(); len(got) != 1 || got[0].LinkPath != path || got[0].Status != share.ReceiveOpen {
		t.Fatalf("stale removal changed current session: %+v", got)
	}
	for _, row := range panel.previous {
		if row.number == stale.number {
			t.Fatalf("archived removal left stale row: %+v", panel.previous)
		}
	}
}
