package sharing

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/uitest"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func TestDeleteSelectedButton(t *testing.T) {
	view, _ := groupTester(t, "notes.txt")
	clickGroupControl(t, view, "选择")
	button, ok := view.AccessByRole(ui.RoleButton, "删除选中")
	if !ok || !button.Disabled {
		t.Fatal("deletion must be disabled before selecting any files")
	}
	clickGroupControl(t, view, "全选文件")
	for _, theme := range []*ui.Theme{components.Theme(ui.LightTheme()), components.Theme(ui.DarkTheme())} {
		view.SetDark(theme.Dark)
		view.Move(0, 0)
		button, ok = view.AccessByRole(ui.RoleButton, "删除选中")
		prev, hasPrev := view.AccessByRole(ui.RoleButton, "移出分组")
		cancel, hasCancel := view.AccessByRole(ui.RoleButton, "取消")
		b := button.Bounds
		if !ok || button.Disabled || button.Offscreen || !hasPrev || !hasCancel || b.H != prev.Bounds.H ||
			b.Y != prev.Bounds.Y || b.X < prev.Bounds.X+prev.Bounds.W || b.X+b.W > cancel.Bounds.X {
			t.Fatalf("selection actions are clipped or misaligned: %v, %v, %v", prev.Bounds, b, cancel.Bounds)
		}
		inner := ui.Rect{X: b.X + 5, Y: b.Y + 5, W: b.W - 10, H: b.H - 10}
		colors := components.ButtonColors(theme, components.Destructive)
		if !uitest.ContainsInk(view, inner, colors.Fill) || !uitest.ContainsInk(view, inner, colors.Ink) {
			t.Fatalf("expected a red label on a pale red button, dark=%v", theme.Dark)
		}
		view.Move(b.X+b.W/2, b.Y+b.H/2)
		fill := view.Image().RGBAAt(int(b.X+6), int(b.Y+b.H/2))
		if fill.R < 150 || fill.G > 80 || fill.B > 80 || !uitest.ContainsInk(view, inner, ui.Hex("#ffffff")) {
			t.Fatalf("expected white text on red on hover, dark=%v, fill=%v", theme.Dark, fill)
		}
		view.Move(0, 0)
		view.Key(0, ui.KeyEnd)
		view.Key(0, ui.KeyLeft)
		if !view.Focused("删除选中") || view.Image().RGBAAt(int(b.X+6), int(b.Y+b.H/2)) != fill {
			t.Fatal("keyboard focus should highlight the delete button")
		}
		view.Key(0, ui.KeyHome)
	}
}

func TestDeleteSelectedAcrossCollapsedAndLooseFiles(t *testing.T) {
	view, store := groupTester(t, "a.txt", "b.txt", "keep.txt")
	group, err := store.CreateGroup("资料", store.Files()[:1])
	if err != nil {
		t.Fatal(err)
	}
	files := store.Files()
	view.Frame()
	click := func(name string) { t.Helper(); clickGroupControl(t, view, name) }
	click("分组 资料")
	click("选择")
	click("全选分组 资料")
	click("选择 b.txt")
	click("删除选中")
	dialog, ok := view.AccessByRole(ui.RoleAlertDialog, "从列表删除选中的文件？")
	if !ok || !view.Focused("取消") || !strings.Contains(dialog.Description, "2 个文件") ||
		!strings.Contains(dialog.Description, "本机原文件会保留") || !view.HasText(files[0].File.Path) ||
		!view.HasText(files[1].File.Path) || view.HasText(files[2].File.Path) {
		t.Fatalf("unexpected deletion preview: %+v, %v", dialog, view.Texts())
	}
	view.Key(0, ui.KeyEscape)
	if !view.HasText("已选 2 项") || !slices.Equal(store.Files(), files) {
		t.Fatal("cancelling lost the selection or removed shares")
	}
	click("删除选中")
	click("确认删除")
	got := store.Catalog()
	if len(got.Groups) != 1 || got.Groups[0] != group || len(got.Files) != 1 || got.Files[0] != files[2] ||
		!view.HasText("0 个文件") || view.HasText("删除选中") {
		t.Fatalf("deleting selected files changed the group or kept the selection: %+v, %v", got, view.Texts())
	}
}

func TestDeleteSelectedRechecksMembershipAndKeepsOtherLinks(t *testing.T) {
	v, files := liveGroup(t)
	view := formTester(v, 532, 420)
	click := func(name string) { t.Helper(); clickGroupControl(t, view, name) }
	group := v.History.Catalog().Groups[0]
	click("选择")
	click("选择 a.txt")
	click("删除选中")
	row, _ := v.History.Lookup(files[0].Path)
	if err := v.History.MoveFiles([]history.Summary{row}, ""); err != nil {
		t.Fatal(err)
	}
	click("确认删除")
	if !v.removal.open || v.removal.issue == nil || len(v.Server().Snapshot()) != 2 {
		t.Fatalf("stale selection was accepted: %+v", v.removal)
	}
	click("取消")
	click("选择 a.txt")
	click("选择 a.txt")
	click("删除选中")
	click("确认删除")
	server := v.Server()
	if len(server.Links(files[0].LinkPath)) != 0 || len(server.Links(files[1].LinkPath)) == 0 ||
		len(server.Links(share.GroupLinkPath(group))) == 0 || v.selected != nil || v.removal.open {
		t.Fatalf("wrong links after deleting one selected file: %+v", server.Snapshot())
	}
}
