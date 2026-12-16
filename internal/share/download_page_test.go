package share

import (
	"html"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestPageUsesSavedMetadataUntilDownloadChecksSource(t *testing.T) {
	s := handlerServer(t)
	path, original := addFile(t, s, "notes.txt", []byte("old"))
	if err := os.WriteFile(path, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, original.ModifiedAt, original.ModifiedAt); err != nil {
		t.Fatal(err)
	}
	// A new file read would detect the changed sample despite matching
	// timestamps, identity and size. Neither browsing nor copying needs one.
	page := linkRequest(s, http.MethodGet, original.LinkPath, "text/html")
	if page.Code != 200 || !strings.Contains(page.Body.String(), original.Name) || len(s.Links(original.LinkPath)) != 1 {
		t.Fatalf("expected a cached landing page: %d", page.Code)
	}
	out := linkRequest(s, http.MethodGet, original.LinkPath+"?download=1", "text/html")
	if out.Code != 404 || len(s.store.Downloads(path)) != 0 || len(s.Links(original.LinkPath)) != 0 {
		t.Fatalf("changed source accepted: %d", out.Code)
	}
}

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
