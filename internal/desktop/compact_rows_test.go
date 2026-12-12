package desktop

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

func compactSharedFileView(a *application, file share.Share, width, height int) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) {
		c.SetTheme(desktopTheme(c.Theme()))
		ui.Column(c).Fill().Padding(22, 24).Children(func() { a.file(c, file) })
	}, width, height)
}

func TestSharedFileRowStatusAndRestrictions(t *testing.T) {
	name := strings.Repeat("项目资料", 10) + ".zip"
	file := share.Share{
		File: history.File{
			Path: "/归档/" + name, Name: name, Size: 4096,
			Limits: history.ShareLimits{LifetimeHours: 24, MaxRequests: 1},
		},
		ID: "open", LinkPath: "/s/open", HasRequests: true,
	}
	a := &application{server: &share.Server{}}
	view := compactSharedFileView(a, file, 550, 220)

	if _, ok := view.AccessByRole(ui.RoleStatus, "已请求"); !ok || view.HasText("请求中") {
		t.Fatalf("terminal history status is not compact: %v", view.Texts())
	}
	for _, label := range []string{"4.0 KiB", "剩余1/1", "24h"} {
		if !view.HasText(label) {
			t.Errorf("missing shared-row label %q: %v", label, view.Texts())
		}
	}
	for _, detail := range []string{"已完成", "历史发送", "连接记录", "请求记录", "192.168."} {
		if view.HasText(detail) {
			t.Errorf("shared row leaked request detail %q: %v", detail, view.Texts())
		}
	}
	file.Active = []share.Transfer{{IP: "192.0.2.8"}}
	view = compactSharedFileView(a, file, 550, 220)
	if _, ok := view.AccessByRole(ui.RoleStatus, "请求中"); !ok || view.HasText("已请求") {
		t.Fatalf("active status did not take precedence: %v", view.Texts())
	}
	completed := share.Share{File: file.File, HasRequests: true, UsedRequests: 1}
	view = compactSharedFileView(a, completed, 550, 220)
	if !view.HasText("剩余0/1") {
		t.Fatalf("completed single-download allowance: %v", view.Texts())
	}

	file.Active = nil
	file.Limits.MaxRequests = 5
	file.UsedRequests = 0
	view = compactSharedFileView(a, file, 550, 220)
	if !view.HasText("剩余5/5") {
		t.Fatalf("fresh quota label is wrong: %v", view.Texts())
	}
	file.UsedRequests = 4
	view = compactSharedFileView(a, file, 550, 220)
	if !view.HasText("剩余1/5") || view.HasText("剩余5/5") {
		t.Fatalf("remaining quota label is wrong: %v", view.Texts())
	}
	file.UsedRequests = 5
	view = compactSharedFileView(a, file, 550, 220)
	if !view.HasText("剩余0/5") || view.HasText("剩余1/5") {
		t.Fatalf("exhausted quota label is wrong: %v", view.Texts())
	}
	file.Size = math.MaxInt64
	file.Limits.LifetimeHours = 2562047
	file.Limits.MaxRequests = math.MaxUint64
	file.UsedRequests = math.MaxUint64 - 1
	view = compactSharedFileView(a, file, 550, 220)
	lastTag, hasTag := view.Find("剩余1/18446744073709551615")
	copyLink, hasCopy := view.AccessByRole(ui.RoleButton, "分享 / 复制 "+name+" 的链接")
	if !hasTag || !hasCopy || lastTag.X+lastTag.W > copyLink.Bounds.X {
		t.Fatalf("limit tags overlap row controls: tag %v, copy %v", lastTag, copyLink.Bounds)
	}
}

func TestSharedFileRowWithoutRestrictionsHasNoTags(t *testing.T) {
	file := share.Share{File: history.File{Path: "/tmp/plain.bin", Name: "plain.bin", Size: 1}, HasRequests: true}
	view := compactSharedFileView(&application{server: &share.Server{}}, file, 550, 220)
	for _, tag := range []string{"剩余", "h"} {
		if view.HasText(tag) {
			t.Errorf("unrestricted row shows tag %q: %v", tag, view.Texts())
		}
	}
}

func TestSharedFileRowHistoryDoesNotChangeHeight(t *testing.T) {
	base := share.Share{File: history.File{Path: "/tmp/height.bin", Name: "height.bin", Size: 1024}}
	withoutHistory := compactSharedFileView(&application{server: &share.Server{}}, base, 550, 220)
	base.HasRequests = true
	withHistory := compactSharedFileView(&application{server: &share.Server{}}, base, 550, 220)

	for _, name := range []string{"查看 height.bin 的详情", "从列表删除 height.bin"} {
		before, beforeOK := withoutHistory.Access(name)
		after, afterOK := withHistory.Access(name)
		if !beforeOK || !afterOK || before.Bounds != after.Bounds {
			t.Fatalf("history changed row geometry for %q: before %v (%t), after %v (%t)", name, before.Bounds, beforeOK, after.Bounds, afterOK)
		}
	}
}
