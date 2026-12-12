package receive

import (
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/uitest"
	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

func formTester(panel *Panel, server *share.Server, directory, downloads string) *ui.Tester {
	view := View{
		Panel:     panel,
		Server:    func() *share.Server { return server },
		Directory: directory,
		Downloads: downloads,
	}
	return ui.NewTester(func(c *ui.Context) {
		c.SetTheme(components.Theme(c.Theme()))
		view.Dialogs(c)
	}, 550, 420)
}

func TestReceiveSpaceFeedbackAtMinimumSize(t *testing.T) {
	panel := &Panel{form: form{
		open: true, noExpiry: true, minutes: "7", maxMiB: "80", estimatedSpace: true,
		space: share.ReceiveSpace{Available: 100 * mebibyte, Total: 400 * mebibyte},
	}}
	const (
		width, height = 550, 420
		capacity      = "磁盘可用 100.0 MiB / 总容量 400.0 MiB"
	)
	v := formTester(panel, &share.Server{}, "/Users/example/Downloads", "/Users/example/Downloads")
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
			len(field.DescribedBy) < 2 || field.DescribedBy[1] != capacity {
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
		hints := field.DescribedBy[2:]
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
				theme := components.Theme(ui.LightTheme())
				if dark {
					theme = components.Theme(ui.DarkTheme())
				}
				color := theme.Danger
				if tc.hint == "80%" {
					color = theme.Warning
				}
				if !uitest.ContainsInk(v, visible(hints[0]), color) {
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

func TestReceiveFormLayoutAndSizeConversion(t *testing.T) {
	panel := &Panel{form: form{open: true, minutes: "10", maxMiB: "1024",
		space: share.ReceiveSpace{Available: 24 * gibibyte, Total: 48 * gibibyte}}}
	v := formTester(panel, &share.Server{}, "/Downloads", "/Downloads")
	theme := components.Theme(ui.LightTheme())
	var first ui.Rect
	for _, title := range []string{"接收码", "有效期（分钟）", "单文件上限（MiB）"} {
		field, ok := v.AccessByRole(ui.RoleTextField, title)
		if !ok || field.Offscreen || len(field.DescribedBy) == 0 {
			t.Fatalf("%s field or subtitle missing: %+v", title, field)
		}
		heading, hasHeading := v.Find(title)
		subtitle, hasSubtitle := v.Find(field.DescribedBy[0])
		if !hasHeading || !hasSubtitle || subtitle.X != heading.X || subtitle.Y < heading.Y+heading.H ||
			!uitest.ContainsInk(v, subtitle, theme.TextMuted) {
			t.Fatalf("%s subtitle is not below its title in gray: title %+v, subtitle %+v", title, heading, subtitle)
		}
		if first.W == 0 {
			first = field.Bounds
		}
		if field.Bounds.X != first.X || field.Bounds.W != first.W {
			t.Fatalf("%s is not aligned with the first field: first %+v, field %+v", title, first, field)
		}
	}
	toggle, hasToggle := v.AccessByRole(ui.RoleSwitch, "不失效")
	minutes, _ := v.AccessByRole(ui.RoleTextField, "有效期（分钟）")
	if !hasToggle || toggle.Offscreen || toggle.Checked || toggle.Bounds.X+toggle.Bounds.W >= minutes.Bounds.X ||
		toggle.Bounds.Y < minutes.Bounds.Y || toggle.Bounds.Y+toggle.Bounds.H > minutes.Bounds.Y+minutes.Bounds.H {
		t.Fatalf("expiry switch is not beside the minutes field: switch %+v, field %+v", toggle, minutes)
	}

	const limitLabel = "单文件上限（MiB）"
	if err := v.Click(limitLabel); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ input, prefix string }{
		{"20480", "20 GiB ="}, {"1536", "1.5 GiB ="}, {"1025", "1.0009765625 GiB ="},
		{"1024", ""}, {"oops", ""},
	} {
		v.Key(ui.Cmd, ui.KeyA)
		v.Type(tc.input)
		field, ok := v.AccessByRole(ui.RoleTextField, limitLabel)
		if !ok || field.Value != tc.input || field.Bounds.X != first.X || field.Bounds.W != first.W {
			t.Fatalf("%s moved the field or changed its value: %+v", tc.input, field)
		}
		if tc.prefix == "" {
			if v.HasText(" GiB =") {
				t.Fatalf("%s unexpectedly showed a GiB conversion", tc.input)
			}
			continue
		}
		prefix, shown := v.Access(tc.prefix)
		if !shown || prefix.Offscreen || prefix.Bounds.X+prefix.Bounds.W >= field.Bounds.X ||
			!uitest.ContainsInk(v, prefix.Bounds, theme.TextMuted) || !strings.Contains(field.Description, tc.prefix) {
			t.Fatalf("%s missing the gray conversion before the field: %+v, field %+v", tc.input, prefix, field)
		}
	}
}

func TestReceiveAvailableSpaceColors(t *testing.T) {
	const total = 200 * gibibyte
	panel := &Panel{form: form{open: true, minutes: "10", maxMiB: "1", space: share.ReceiveSpace{Total: total}}}
	v := formTester(panel, &share.Server{}, "/Downloads", "/Downloads")
	for _, base := range []*ui.Theme{ui.LightTheme(), ui.DarkTheme()} {
		v.SetDark(base.Dark)
		theme := components.Theme(base)
		for _, tc := range []struct {
			available uint64
			color     ui.Color
		}{
			{50*gibibyte + 1, theme.TextMuted}, {50 * gibibyte, theme.Warning},
			{10 * gibibyte, theme.Warning}, {10*gibibyte - 1, theme.Danger},
		} {
			panel.form.space.Available = tc.available
			v.Frame()
			label := "磁盘可用 " + transferfmt.ByteSize(tc.available) + " / 总容量 " + transferfmt.ByteSize(total)
			capacity, ok := v.Access(label)
			if !ok || capacity.Offscreen || !uitest.ContainsInk(v, capacity.Bounds, tc.color) {
				t.Fatalf("%d available bytes, dark=%v: expected capacity text in %+v", tc.available, base.Dark, tc.color)
			}
		}
	}
}

func TestConfirmReceiveRechecksDirectorySpace(t *testing.T) {
	server := &share.Server{}
	panel := &Panel{}
	directory := t.TempDir()
	view := View{
		Panel: panel, Server: func() *share.Server { return server },
		Directory: directory, Downloads: directory,
	}
	panel.newForm(directory, directory)
	f := &panel.form
	if f.spaceErr != nil {
		t.Fatal(f.spaceErr)
	}
	want := min(f.space.MaxFileBytes(), share.ReceiveDefaultMaxBytes) / mebibyte
	if f.maxMiB != strconv.FormatInt(want, 10) {
		t.Fatalf("default limit = %s MiB, want %d MiB", f.maxMiB, want)
	}
	largerMiB := int64(f.space.Total/mebibyte) + 1
	f.space = share.ReceiveSpace{Available: uint64(largerMiB) * mebibyte, Total: uint64(largerMiB) * mebibyte}
	f.maxMiB = strconv.FormatInt(largerMiB, 10)
	v := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(components.Theme(c.Theme()))
		view.Dialogs(c)
	}, 550, 420)
	if err := v.Click("确认开启"); err != nil {
		t.Fatal(err)
	}
	if confirm, ok := v.AccessByRole(ui.RoleButton, "确认开启"); !ok || !confirm.Disabled ||
		!v.HasText("单文件上限超过可用空间") || f.open == false || len(server.ReceiveSnapshot()) != 0 {
		t.Fatalf("stale capacity permitted a session or hid the cause: %v", v.Texts())
	}
}

func TestReceiveFormLimits(t *testing.T) {
	f := form{space: share.ReceiveSpace{Available: 16 << 30, Total: 64 << 30}}
	for _, minutes := range []string{"0", "1.5", strconv.FormatInt(math.MaxInt64/int64(time.Minute)+1, 10)} {
		f.minutes = minutes
		if _, err := f.lifetime(); err == nil {
			t.Errorf("accepted invalid minutes %q", minutes)
		}
	}
	for _, size := range []string{"", "-1", "0.1", "16385", strconv.FormatInt(math.MaxInt64, 10)} {
		f.maxMiB = size
		if _, err := f.fileLimit(); err == nil {
			t.Errorf("accepted invalid limit %q", size)
		}
	}
	f.maxMiB = "16384"
	if size, err := f.fileLimit(); err != nil || size != 16<<30 {
		t.Fatalf("limit equal to available space: %d, %v", size, err)
	}
	f.space.Available = mebibyte - 1
	if _, err := f.fileLimit(); err == nil || !strings.Contains(err.Error(), "不足 1 MiB") {
		t.Fatalf("sub-MiB free space: %v", err)
	}
}
