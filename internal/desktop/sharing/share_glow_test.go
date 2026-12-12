package sharing

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func sharedGlowFile(name, id string, revoked bool, active ...share.Transfer) share.Share {
	return share.Share{
		ID: id, LinkPath: "/s/" + id, Revoked: revoked, Active: active,
		File: history.File{
			Path: "/Downloads/" + name,
			Name: name,
			Size: 100 << 20,
		},
		Source: share.SourceStatus{Kind: share.SourceOK},
	}
}

func sharedGlowView(files []share.Share, width, height int) *ui.Tester {
	server := &share.Server{}
	v := View{
		Panel:  &Panel{},
		Server: func() *share.Server { return server },
	}
	return ui.NewTesterWith(func(c *ui.Context) {
		c.SetTheme(components.Theme(c.Theme()))
		ui.Column(c).Fill().Padding(10, 24).Children(func() {
			v.List(c, files, false)
		})
	}, width, height, ui.TesterOptions{Now: time.Unix(100, 0)})
}

func TestSharedOpenLinkUsesTransferGlow(t *testing.T) {
	view := sharedGlowView([]share.Share{
		sharedGlowFile("open.bin", "open", false),
	}, 600, 240)
	if !view.HasText("共享中") || !view.FramePending() {
		t.Fatalf("an open link should animate before its first download: %v, pending=%v", view.Texts(), view.FramePending())
	}
}

func TestSharedGlowFollowsRevocationAndReaders(t *testing.T) {
	files := []share.Share{sharedGlowFile("draining.bin", "draining", false, share.Transfer{TotalBytes: 100})}
	view := sharedGlowView(files, 600, 240)
	if !view.FramePending() {
		t.Fatal("a shared link with an accepted reader should animate")
	}
	files[0].Revoked = true
	view.Frame()
	// Once the switch finishes sliding, only the accepted reader keeps the glow moving.
	view.Advance(time.Second)
	if !view.HasText("请求中") || !view.FramePending() {
		t.Fatalf("a revoked link with an accepted reader should keep animating: %v, pending=%v", view.Texts(), view.FramePending())
	}

	files[0].Active = nil
	view.Frame()
	if view.HasText("共享中") || view.HasText("请求中") || view.FramePending() {
		t.Fatalf("a revoked link without readers should be idle after one frame: %v, pending=%v", view.Texts(), view.FramePending())
	}
}

func TestSharedListReservesGlowInsetAndStopsOffscreenAnimation(t *testing.T) {
	files := []share.Share{
		sharedGlowFile("000-open.bin", "open", false),
		sharedGlowFile("001-open.bin", "second", false),
	}
	for i := 1; i < 12; i++ {
		files = append(files, sharedGlowFile(fmt.Sprintf("idle-%02d.bin", i), fmt.Sprintf("idle%02d", i), true))
	}
	view := sharedGlowView(files, 600, 220)
	toolbar, hasToolbar := view.AccessByRole(ui.RoleToolbar, "共享文件操作")
	list, hasList := view.AccessByRole(ui.RoleList, "共享文件列表")
	button, hasButton := view.AccessByRole(ui.RoleButton, "添加共享")
	if !hasToolbar || !hasList || !hasButton || toolbar.Bounds.X != list.Bounds.X ||
		button.Bounds.X != list.Bounds.X+components.ListInset {
		t.Fatalf("shared list did not reserve the common inset: button=%+v toolbar=%+v list=%+v", button.Bounds, toolbar.Bounds, list.Bounds)
	}
	if !view.FramePending() {
		t.Fatal("visible open link did not request an animation frame")
	}

	view.Scroll(300, 180, 0, 2000)
	view.Frame()
	if view.FramePending() {
		t.Fatal("an open link kept requesting frames after leaving the list viewport")
	}

	view.Scroll(300, 180, 0, -2000)
	view.Frame()
	if !view.FramePending() {
		t.Fatal("an open link did not resume animation after returning to the viewport")
	}
}
