package desktop

import (
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/share"
)

func TestReceiveSpaceFeedbackAtMinimumSize(t *testing.T) {
	a := &application{receive: receiveControls{
		directory: "/Users/example/Downloads",
		form: receiveForm{
			open: true, noExpiry: true, minutes: "7", maxMiB: "80", estimatedSpace: true,
			space: share.ReceiveSpace{Available: 100 * mebibyte, Total: 400 * mebibyte},
		},
	}}
	const (
		width, height = 550, 420
		capacity      = "磁盘可用 100.0 MiB / 总容量 400.0 MiB"
	)
	v := ui.NewTester(a.view, width, height)
	scrollBy := func(dy float32) {
		t.Helper()
		scroll, ok := v.AccessByRole(ui.RoleScroll, "")
		if !ok || scroll.Offscreen {
			t.Fatal("missing the receive form's scroll viewport")
		}
		box := scroll.Bounds
		v.Scroll(box.X+box.W/2, box.Y+box.H/2, 0, dy)
	}
	visible := func(label string) ui.Rect {
		t.Helper()
		box, found := v.Find(label)
		node, accessible := v.Access(label)
		if !found || !accessible || node.Offscreen || box.H <= 0 || box.W <= 0 ||
			node.Bounds.H+1 < box.H || node.Bounds.W+1 < box.W ||
			box.X < 0 || box.Y < 0 || box.X+box.W > width || box.Y+box.H > height {
			t.Fatalf("%q does not fit: layout %+v, accessibility %+v", label, box, node)
		}
		return box
	}
	for _, tc := range []struct {
		size, hint string
		invalid    bool
	}{
		{"80", "", false}, {"81", "80%", false}, {"90", "80%", false},
		{"91", "90%", false}, {"100", "90%", false}, {"101", "超过可用空间，最多可填 100 MiB", true},
	} {
		if err := v.Click("单文件上限（MiB）"); err != nil {
			t.Fatal(err)
		}
		v.Key(ui.Cmd, ui.KeyA)
		v.Type(tc.size)
		field, ok := v.AccessByRole(ui.RoleTextField, "单文件上限（MiB）")
		confirm, hasConfirm := v.AccessByRole(ui.RoleButton, "确认开启")
		if !ok || !hasConfirm || field.Invalid != tc.invalid || confirm.Disabled != tc.invalid ||
			!strings.Contains(field.Description, capacity) {
			t.Fatalf("%s MiB: field %+v, confirm %+v", tc.size, field, confirm)
		}
		visible(share.ReceiveNoExpiryNotice)
		footer := visible("确认开启")
		scrollBy(height)
		visible(capacity)
		visible("容量按上级文件夹估算。确认时会创建下载文件夹并重新检查容量。")
		if after := visible("确认开启"); after != footer {
			t.Fatalf("scrolling moved the confirmation button from %+v to %+v", footer, after)
		}
		visible("取消")
		hints := field.DescribedBy[1:]
		if tc.invalid {
			hints = field.ErrorMessage
		}
		if tc.hint == "" {
			if len(hints) != 0 {
				t.Fatalf("%s MiB unexpectedly reported %v", tc.size, hints)
			}
		} else {
			if len(hints) != 1 || !strings.Contains(hints[0], tc.hint) {
				t.Fatalf("%s MiB: got hints %v, want %q", tc.size, hints, tc.hint)
			}
			for _, dark := range []bool{false, true} {
				v.SetDark(dark)
				theme := desktopTheme(ui.LightTheme())
				if dark {
					theme = desktopTheme(ui.DarkTheme())
				}
				color := theme.Danger
				if tc.hint == "80%" {
					color = theme.Warning
				}
				if !containsInk(v, visible(hints[0]), color) {
					t.Fatalf("%s MiB, dark=%v: expected hint in %+v", tc.size, dark, color)
				}
			}
		}
		scrollBy(-height)
	}
	if err := v.Click("不失效"); err != nil {
		t.Fatal(err)
	}
	if field, ok := v.AccessByRole(ui.RoleTextField, "有效期（分钟）"); !ok ||
		field.Disabled || field.Value != "7" || v.HasText(share.ReceiveNoExpiryNotice) {
		t.Fatalf("switching back to a finite lifetime: %+v, %v", field, v.Texts())
	}
}

func containsInk(v *ui.Tester, bounds ui.Rect, want ui.Color) bool {
	frame := v.Image()
	for y := int(bounds.Y); y < int(bounds.Y+bounds.H); y++ {
		for x := int(bounds.X); x < int(bounds.X+bounds.W); x++ {
			pixel := frame.RGBAAt(x, y)
			if pixel.R == want.R && pixel.G == want.G && pixel.B == want.B {
				return true
			}
		}
	}
	return false
}

func TestConfirmReceiveRechecksDirectorySpace(t *testing.T) {
	a := &application{server: &share.Server{}, receive: receiveControls{directory: t.TempDir()}}
	a.newReceiveForm()
	f := &a.receive.form
	if f.spaceErr != nil {
		t.Fatal(f.spaceErr)
	}
	// Simulate a preview on a larger disk. The chosen limit cannot fit on the
	// actual volume even if every file there were removed after the preview.
	largerMiB := int64(f.space.Total/mebibyte) + 1
	f.space = share.ReceiveSpace{Available: uint64(largerMiB) * mebibyte, Total: uint64(largerMiB) * mebibyte}
	f.maxMiB = strconv.FormatInt(largerMiB, 10)
	v := ui.NewTester(a.view, 550, 420)
	if err := v.Click("确认开启"); err != nil {
		t.Fatal(err)
	}
	if confirm, ok := v.AccessByRole(ui.RoleButton, "确认开启"); !ok || !confirm.Disabled ||
		!v.HasText("单文件上限超过可用空间") || !f.open || len(a.server.ReceiveSnapshot()) != 0 {
		t.Fatalf("stale capacity permitted a session or hid the cause: %v", v.Texts())
	}
}
