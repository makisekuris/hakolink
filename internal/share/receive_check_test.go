package share

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestReceiveCheckDoesNotStartUpload(t *testing.T) {
	s := handlerServer(t)
	dir := t.TempDir()
	link := openTestReceive(t, s, ReceiveOptions{
		Directory: dir, Lifetime: ReceiveLinkLifetime, MaxBytes: 4,
		OnStart: func(f ReceivedFile) { t.Errorf("unexpected upload notification for %q", f.Name) },
	})
	deadline := s.ReceiveSnapshot()[0].ExpiresAt
	name := url.QueryEscape("收件 + 1.txt")
	check := link + "?check=" + name + "&size=4"
	for range maxReceiveRequests + 1 {
		w := receiveRequest(s, "POST", check, nil)
		if w.Code != 204 || w.Body.Len() != 0 {
			t.Fatalf("check = %d %q, want 204 with no body", w.Code, w.Body)
		}
		if w.Header().Get("Connection") != "close" {
			t.Fatal("check connection could be reused for the upload")
		}
	}
	if row := s.ReceiveSnapshot()[0]; !row.ExpiresAt.Equal(deadline) || len(row.Files) != 0 {
		t.Fatalf("check changed session: %+v", row)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("directory after checks = %v, %v", entries, err)
	}

	s.CloseReceive(link)
	if got := receiveRequest(s, "POST", check, nil).Code; got != 404 {
		t.Fatalf("check after closure = %d, want 404", got)
	}
	if got := receiveRequest(s, "POST", link+"?name="+name, strings.NewReader("data")).Code; got != 404 {
		t.Fatalf("upload after successful check and closure = %d, want 404", got)
	}
}

func TestReceiveCheckValidation(t *testing.T) {
	s := handlerServer(t)
	link := openTestReceive(t, s, ReceiveOptions{Directory: t.TempDir(), MaxBytes: 4})
	local := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8000}
	ctx := context.WithValue(t.Context(), http.LocalAddrContextKey, local)
	const origin = "http://127.0.0.1:8000"
	const binary = "application/octet-stream"
	const check = "check=x&size=1"
	for _, tc := range []struct {
		query, origin, contentType, body string
		status                           int
	}{
		{"check=x&size=0", origin, binary, "", 204},
		{check, "null", binary, "", 403},
		{check, "http://127.0.0.2:8000", binary, "", 403},
		{check, origin, "text/plain", "", 415},
		{check, origin, binary, "x", 400},
		{check + "&name=x", origin, binary, "", 400},
		{"check=..%2Fx&size=1", origin, binary, "", 400},
		{"check=x", origin, binary, "", 400},
		{"check=x&size=-1", origin, binary, "", 400},
		{"check=x&size=9223372036854775808", origin, binary, "", 400},
		{"check=x&size=1.5", origin, binary, "", 400},
		{"check=x&size=5", origin, binary, "", 413},
	} {
		r := httptest.NewRequestWithContext(ctx, "POST", origin+link+"?"+tc.query, strings.NewReader(tc.body))
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Content-Type", tc.contentType)
		w := httptest.NewRecorder()
		s.serveHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("check %+v returned %d", tc, w.Code)
		}
	}
	if files := s.ReceiveSnapshot()[0].Files; len(files) != 0 {
		t.Fatalf("checks created transfer records: %+v", files)
	}
}
