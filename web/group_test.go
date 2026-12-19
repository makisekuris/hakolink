package web

import (
	"html"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestGroupPageListsFilesAndEscapesRecipientValues(t *testing.T) {
	const (
		groupName = `研发 <共享> & "秋季"`
		fileName  = `报告 & <最终>.txt`
		member    = "/g/group-key/files/member-key"
	)
	files := []GroupFile{
		{Name: fileName, Size: 2048, Path: member},
		{Name: fileName, Size: 0, Path: "/g/group-key/files/second-member"},
	}
	get := httptest.NewRecorder()
	ServeGroupPage(get, httptest.NewRequest(http.MethodGet, "/g/group-key", nil), groupName, files)
	body := get.Body.String()
	escapedGroup := html.EscapeString(groupName)
	escapedFile := html.EscapeString(fileName)
	for _, want := range []string{
		"<title>" + escapedGroup + " · HakoLink</title>",
		"<h1 class=\"group-name\" dir=\"auto\">" + escapedGroup + "</h1>",
		"2 个文件",
		escapedFile,
		"2.0 KiB",
		"0 B",
		`href="` + member + `" download`,
		`href="/g/group-key/files/second-member" download`,
		`data-size="2048" disabled hidden`,
		`id="selection" hidden`,
		`id="batch" type="button" hidden`,
		"全部下载", "下载所选", "HakoLink-Batch",
		"刷新文件列表",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET page is missing %q", want)
		}
	}
	if got := strings.Count(body, escapedFile); got != 2 {
		t.Errorf("escaped duplicate file name count = %d, want 2", got)
	}
	if strings.Contains(body, "/private/") || strings.Contains(body, "/s/direct-key") {
		t.Error("GET page exposed a local path or direct download key")
	}
	if got := get.Header().Get("Content-Length"); got != strconv.Itoa(len(body)) {
		t.Errorf("Content-Length = %q, want %d", got, len(body))
	}
	for header, want := range map[string]string{
		"Content-Type":    "text/html; charset=utf-8",
		"Cache-Control":   "no-store",
		"Referrer-Policy": "no-referrer",
	} {
		if got := get.Header().Get(header); got != want {
			t.Errorf("GET %s = %q, want %q", header, got, want)
		}
	}
}

func TestGroupBatchOnlyAppearsWithMultipleMembers(t *testing.T) {
	file := GroupFile{Name: "report.txt", Path: "/g/g/files/f", Size: 231}
	for _, files := range [][]GroupFile{nil, {file}} {
		out := httptest.NewRecorder()
		ServeGroupPage(out, httptest.NewRequest("GET", "/g/g", nil), "Files", files)
		page := out.Body.String()
		if strings.Contains(page, `id="batch"`) || strings.Contains(page, `type="checkbox"`) || strings.Contains(page, "<script>") {
			t.Fatalf("batch controls present with %d files", len(files))
		}
		if len(files) == 1 && !strings.Contains(page, `href="/g/g/files/f" download`) {
			t.Fatal("the ordinary file link should work without JavaScript")
		}
	}
}

func TestGroupPageEmptyGroupAndHead(t *testing.T) {
	const name = `空组 & <测试>`
	get := httptest.NewRecorder()
	ServeGroupPage(get, httptest.NewRequest(http.MethodGet, "/g/empty", nil), name, nil)
	body := get.Body.String()
	for _, want := range []string{
		"0 个文件",
		"暂无可下载文件",
		"稍后刷新，查看最新的共享文件。",
		"刷新",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("empty GET page is missing %q", want)
		}
	}
	if strings.Contains(body, `<li class="group-file">`) {
		t.Error("empty group rendered a file row")
	}

	head := httptest.NewRecorder()
	ServeGroupPage(head, httptest.NewRequest(http.MethodHead, "/g/empty", nil), name, nil)
	if head.Body.Len() != 0 {
		t.Errorf("HEAD returned %d bytes", head.Body.Len())
	}
	if head.Code != http.StatusOK {
		t.Errorf("HEAD status = %d, want %d", head.Code, http.StatusOK)
	}
	if got, want := head.Header().Get("Content-Length"), strconv.Itoa(len(body)); got != want {
		t.Errorf("HEAD Content-Length = %q, want %q", got, want)
	}
}
