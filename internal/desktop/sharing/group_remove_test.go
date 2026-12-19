package sharing

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/uitest"
	"hakolink/internal/share"
)

func TestRemoveAllMenuWarning(t *testing.T) {
	view, store := groupTester(t, "notes.txt")
	if _, err := store.CreateGroup("资料", store.Files()); err != nil {
		t.Fatal(err)
	}
	for _, theme := range []*ui.Theme{components.Theme(ui.LightTheme()), components.Theme(ui.DarkTheme())} {
		view.SetDark(theme.Dark)
		view.Frame()
		clickGroupControl(t, view, "资料 的更多操作")
		item, ok := view.AccessByRole(ui.RoleMenuItem, "删除全部")
		if !ok || item.Disabled || item.Offscreen {
			t.Fatalf("missing removal action: %+v", item)
		}
		b := item.Bounds
		// Sample the far edge to check that the warning fills the whole row.
		x, y := int(b.X+b.W-5), int(b.Y+b.H/2)
		normal := view.Image().RGBAAt(x, y)
		inner := ui.Rect{X: b.X + 6, Y: b.Y + 5, W: b.W - 12, H: b.H - 10}
		colors := components.ButtonColors(theme, components.Destructive)
		if ui.RGB(normal.R, normal.G, normal.B) != colors.Fill || !uitest.ContainsInk(view, inner, colors.Ink) {
			t.Fatalf("expected red text on a red tint, dark=%v, fill=%v", theme.Dark, normal)
		}
		view.Move(b.X+b.W/2, b.Y+b.H/2)
		hover := view.Image().RGBAAt(x, y)
		if hover.R < 150 || hover.G > 80 || hover.B > 80 || !uitest.ContainsInk(view, inner, ui.Hex("#ffffff")) {
			t.Fatalf("expected highlighted white text on red, dark=%v, fill=%v", theme.Dark, hover)
		}
		view.Key(0, ui.KeyHome)
		if got := view.Image().RGBAAt(x, y); got != normal {
			t.Fatalf("moving off the action left its highlight: %v", got)
		}
		view.Key(0, ui.KeyEnd)
		if got := view.Image().RGBAAt(x, y); got != hover {
			t.Fatalf("keyboard highlight = %v, pointer highlight = %v", got, hover)
		}
		view.Key(0, ui.KeyEscape)
	}
}

func TestRemoveAllGroupMembersNeedsConfirmation(t *testing.T) {
	v, files := liveGroup(t)
	group := v.History.Catalog().Groups[0]
	server := v.Server()
	if err := server.Revoke(files[1].ID); err != nil {
		t.Fatal(err)
	}
	view := formTester(v, 532, 420)
	click := func(label string) { t.Helper(); clickGroupControl(t, view, label) }
	click("分组 资料")
	open := func() {
		t.Helper()
		click("资料 的更多操作")
		dissolve, ok := view.AccessByRole(ui.RoleMenuItem, "解散分组")
		remove, found := view.AccessByRole(ui.RoleMenuItem, "删除全部")
		if !ok || !found || remove.Disabled || remove.Offscreen || remove.Bounds.Y <= dissolve.Bounds.Y {
			t.Fatalf("unexpected group actions: %+v, %+v", dissolve, remove)
		}
		click("删除全部")
		dialog, ok := view.AccessByRole(ui.RoleAlertDialog, "删除分组和全部共享记录？")
		if !ok || !view.Focused("取消") || !strings.Contains(dialog.Description, "资料") ||
			!strings.Contains(dialog.Description, "2 个文件") || !strings.Contains(dialog.Description, "下载记录") ||
			!strings.Contains(dialog.Description, "原文件会保留") {
			t.Fatalf("missing removal warning or focus on Cancel: %+v, %v", dialog, view.Texts())
		}
		if confirm, ok := view.AccessByRole(ui.RoleButton, "确认删除"); !ok || confirm.Offscreen || confirm.Disabled {
			t.Fatalf("inaccessible confirmation: %+v", confirm)
		}
	}
	groupPath := share.GroupLinkPath(group)
	for _, key := range []ui.Key{ui.KeyEscape, ui.KeyEnter} {
		open()
		view.Key(0, key)
		if v.groupEdit.open || len(v.History.Files()) != 2 || len(server.Links(groupPath)) == 0 ||
			len(server.Links(files[0].LinkPath)) == 0 {
			t.Fatalf("cancelling with %v changed the group", key)
		}
	}
	open()
	click("确认删除")
	if got := v.History.Catalog(); len(got.Groups) != 0 || len(got.Files) != 0 ||
		len(server.Links(groupPath)) != 0 || len(server.Links(files[0].LinkPath)) != 0 || v.groupEdit.open {
		t.Fatalf("group or shares remained after removal: %+v, %v", got, view.Texts())
	}
	for _, file := range files {
		if data, err := os.ReadFile(file.Path); err != nil || string(data) != file.Name {
			t.Fatalf("source file %s changed: %q, %v", file.Name, data, err)
		}
	}
}

func TestRemoveAllOfflineRechecksGroupBeforeDeletion(t *testing.T) {
	view, store := groupTester(t, "a.txt", "b.txt", "outside.txt")
	files := store.Files()
	group, err := store.CreateGroup("资料", files[:1])
	if err != nil {
		t.Fatal(err)
	}
	view.Frame()
	click := func(label string) { t.Helper(); clickGroupControl(t, view, label) }
	click("资料 的更多操作")
	click("删除全部")
	if err := store.MoveFiles(files[1:2], group.ID); err != nil {
		t.Fatal(err)
	}
	click("确认删除")
	if len(store.Files()) != 3 || !view.HasText("删除分组和全部共享记录？") {
		t.Fatalf("a stale confirmation removed files or closed the dialog: %v", view.Texts())
	}
	click("取消")
	click("资料 的更多操作")
	click("删除全部")
	click("确认删除")
	got := store.Catalog()
	if len(got.Groups) != 0 || len(got.Files) != 1 || got.Files[0] != files[2] {
		t.Fatalf("unexpected remaining shares: %+v", got)
	}
}
