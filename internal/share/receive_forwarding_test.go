package share

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestReceiveForwardedHTTPUpload(t *testing.T) {
	s := startTestServer(t, nil, 0)
	dir := t.TempDir()
	path := openTestReceive(t, s, ReceiveOptions{Directory: dir, MaxBytes: 4})
	// Forward to a different port while keeping the browser's Host header.
	proxy := httptest.NewServer(&httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.Out.URL.Scheme = "http"
			r.Out.URL.Host = fmt.Sprintf("127.0.0.1:%d", s.Port())
		},
	})
	defer proxy.Close()
	client := proxy.Client()
	client.Timeout = 5 * time.Second
	link := proxy.URL + path
	resp, err := client.Get(link)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	page, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET receive page = %d, %v", resp.StatusCode, err)
	}
	match := regexp.MustCompile(`data-upload-token="([^"]+)"`).FindSubmatch(page)
	if match == nil {
		t.Fatal("receive page has no upload token")
	}
	token := string(match[1])

	post := func(query, body, token string, want int) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), "POST", link+query, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/octet-stream")
		req.Header.Set("Origin", proxy.URL)
		if token != "" {
			req.Header.Set("HakoLink-Upload-Token", token)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("POST %s = %d, want %d", query, resp.StatusCode, want)
		}
	}
	const check = "?check=file.txt&size=4"
	const upload = "?name=file.txt"
	post(check, "", "", 403)
	post(upload, "data", "", 403)
	post(check, "", token, 204)
	post(upload, "data", token, 201)
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatalf("directory after forwarded upload = %v, %v", entries, err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "file.txt")); err != nil || string(data) != "data" {
		t.Fatalf("forwarded file = %q, %v", data, err)
	}
}
