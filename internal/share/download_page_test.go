package share

import (
	"html"
	"net/http"
	"strings"
	"testing"
)

func TestDownloadPageAndFileResponses(t *testing.T) {
	s := handlerServer(t)
	const data = "file contents"
	_, file := addFile(t, s, "说明 & example.txt", []byte(data))

	const browserAccept = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
	page := linkRequest(s, http.MethodGet, file.LinkPath, browserAccept)
	if page.Code != http.StatusOK || page.Header().Get("Content-Type") != "text/html; charset=utf-8" ||
		page.Header().Get("Content-Disposition") != "" {
		t.Fatalf("download page returned %d, headers %v", page.Code, page.Header())
	}
	body := page.Body.String()
	for _, want := range []string{html.EscapeString(file.Name), "13 B", `href="?download=1" download>下载文件</a>`} {
		if !strings.Contains(body, want) {
			t.Errorf("download page is missing %q", want)
		}
	}
	if strings.Contains(body, "<script") || strings.Contains(body, "自动开始") {
		t.Error("download page must wait for the visitor to activate the download link")
	}
	if page.Header().Get("Cache-Control") != "no-store" || page.Header().Get("Vary") != "Accept" {
		t.Errorf("download page headers = %v", page.Header())
	}
	if row := s.Snapshot()[0]; row.Completed != 0 || row.BytesSent != 0 || len(row.Active) != 0 {
		t.Errorf("viewing the page counted as a download: %+v", row)
	}
	if downloads := s.store.Downloads(file.Path); len(downloads) != 0 {
		t.Errorf("viewing the page added history: %+v", downloads)
	}

	for _, tc := range []struct {
		name, query, accept string
	}{
		{name: "curl", accept: "*/*"},
		{name: "HTML rejected", accept: "text/html;q=0, */*"},
		{name: "forced download", query: "?download=1", accept: browserAccept},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fileResponse := linkRequest(s, http.MethodGet, file.LinkPath+tc.query, tc.accept)
			if fileResponse.Code != http.StatusOK || fileResponse.Body.String() != data ||
				fileResponse.Header().Get("Content-Type") != "application/octet-stream" ||
				!strings.HasPrefix(fileResponse.Header().Get("Content-Disposition"), "attachment;") {
				t.Fatalf("file response = %d %q, headers %v", fileResponse.Code, fileResponse.Body, fileResponse.Header())
			}
			if fileResponse.Header().Get("Cache-Control") != "no-store" || fileResponse.Header().Get("Vary") != "Accept" {
				t.Errorf("file response headers = %v", fileResponse.Header())
			}
		})
	}
}
