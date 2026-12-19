package share

import (
	"bytes"
	"context"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"hakolink/internal/history"
)

func (f groupLinkFixture) controlPath() string {
	return GroupLinkPath(f.group) + "/batch/" + f.member.Membership.EntryKey
}

func TestGroupBatchStreamsTicketBeforeServingOriginal(t *testing.T) {
	original := []byte{0, 1, 2, 0xff, 0x80, 0}
	s, f := newGroupLinkFixture(t, history.ShareLimits{MaxRequests: 1}, original)
	ts := httptest.NewServer(http.HandlerFunc(s.serveHTTP))
	defer ts.Close()
	client := ts.Client()
	client.Timeout = 5 * time.Second

	// The page needs the response headers while the control body is still
	// open. A buffered response would deadlock the two requests.
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+f.controlPath(), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", ts.URL)
	req.Header.Set(groupBatchHeader, "1")
	control, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Body.Close()
	token := control.Header.Get(groupBatchHeader)
	if control.StatusCode != http.StatusOK || token == "" {
		t.Fatalf("control response: %s %v", control.Status, control.Header)
	}
	assertNoGroupDownload(t, s, f)

	file, err := client.Get(ts.URL + groupMemberPath(f.group, f.member) + "?batch=" + token)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Body.Close()
	kind, params, err := mime.ParseMediaType(file.Header.Get("Content-Disposition"))
	if err != nil || kind != "attachment" || params["filename"] != f.direct.Name {
		t.Fatalf("original filename: %v %v", file.Header, err)
	}
	if body, err := io.ReadAll(file.Body); err != nil || file.StatusCode != http.StatusOK || !bytes.Equal(body, original) {
		t.Fatalf("file response: %s %x %v", file.Status, body, err)
	}
	if result, err := io.ReadAll(control.Body); err != nil || strings.TrimSpace(string(result)) != "sent" {
		t.Fatalf("send result: %q %v", result, err)
	}
	if len(s.store.Downloads(f.path)) != 1 || request(s, http.MethodGet, f.direct.LinkPath, nil).Code != http.StatusNotFound {
		t.Fatal("the batch did not consume exactly one download from the original link")
	}
}

// Run inside synctest so the first flush and the final send can be checked
// independently without blocking on real network or timer delays.
func (f groupLinkFixture) offer(t *testing.T, s *Server, ctx context.Context) (*httptest.ResponseRecorder, string) {
	t.Helper()
	w := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, f.controlPath(), nil)
	r.Header.Set(groupBatchHeader, "1")
	go s.serveHTTP(w, r)
	synctest.Wait()
	token := w.Header().Get(groupBatchHeader)
	if w.Code != 200 || !w.Flushed || token == "" || strings.TrimSpace(w.Body.String()) != "" ||
		w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("invalid batch offer: %d %v %q", w.Code, w.Header(), w.Body)
	}
	return w, groupMemberPath(f.group, f.member) + "?batch=" + token
}

func TestGroupBatchSerializesAcrossGroupsAndStopsOnlyPendingFiles(t *testing.T) {
	s, first := newGroupLinkFixture(t, history.ShareLimits{MaxRequests: 2}, []byte("first"))
	path, direct := addFile(t, s, "other.txt", []byte("other"))
	other := openTestGroup(t, s, "Other", []history.Summary{summaryForPath(t, s, path)})
	second := groupLinkFixture{path: path, direct: direct, group: other, member: summaryForPath(t, s, path)}
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		_, file := first.offer(t, s, ctx)
		assertNoGroupDownload(t, s, first)
		if f := s.files[first.direct.ID]; f.file != nil || f.refs != 1 {
			t.Fatal("batch offer opened the source")
		}
		checkBusy := func() {
			t.Helper()
			w := request(s, "POST", second.controlPath(), map[string]string{groupBatchHeader: "1"})
			if w.Code != 429 || w.Header().Get("Retry-After") == "" || w.Header().Get(groupBatchHeader) != "" {
				t.Fatalf("concurrent offer: %d %v", w.Code, w.Header())
			}
		}
		checkBusy()
		assertNoGroupDownload(t, s, second)
		// Stopping a queue during the download must leave it in possession
		// of the slot until the file and its accounting have finished.
		out := httptest.NewRecorder()
		s.serveHTTP(pausedDownloadHeaders{ResponseWriter: out, pause: func() {
			stop()
			synctest.Wait()
			checkBusy()
			if got := request(s, "GET", file, nil); got.Code != 404 {
				t.Fatalf("duplicate claim = %d", got.Code)
			}
			if got := request(s, "GET", direct.LinkPath, nil); got.Body.String() != "other" {
				t.Fatalf("direct link blocked by batch: %d", got.Code)
			}
		}}, httptest.NewRequest("GET", file, nil))
		if out.Code != 200 || out.Body.String() != "first" || len(s.store.Downloads(first.path)) != 1 {
			t.Fatal("stopping the queue interrupted the active send")
		}
		control, next := second.offer(t, s, t.Context())
		got := request(s, "GET", next, nil)
		synctest.Wait()
		if got.Body.String() != "other" || strings.TrimSpace(control.Body.String()) != "sent" {
			t.Fatalf("second group: %d, control %q", got.Code, control.Body)
		}
	})
}

func TestGroupBatchTicketRequiresCurrentMemberAndOneClaim(t *testing.T) {
	s, f := newGroupLinkFixture(t, history.ShareLimits{MaxRequests: 1}, []byte("one"))
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		_, expired := f.offer(t, s, ctx)
		cancel()
		synctest.Wait()
		control, file := f.offer(t, s, t.Context())
		for _, path := range []string{expired, file + "x", file + "&batch=bad",
			strings.Replace(file, f.member.Membership.EntryKey, "wrong", 1),
			strings.Replace(file, f.group.Link.Key, "wrong", 1)} {
			if w := request(s, "GET", path, nil); w.Code != 404 {
				t.Fatalf("invalid ticket %q returned %d", path, w.Code)
			}
		}
		if err := s.store.MoveFiles([]history.Summary{f.member}, ""); err != nil {
			t.Fatal(err)
		}
		if w := request(s, "GET", file, nil); w.Code != 404 {
			t.Fatalf("moved member returned %d", w.Code)
		}
		synctest.Wait()
		if result := strings.TrimSpace(control.Body.String()); result != "failed" {
			t.Fatalf("moved member result = %q", result)
		}
		assertNoGroupDownload(t, s, f)
		headers := map[string]string{groupBatchHeader: "1"}
		if w := request(s, "POST", f.controlPath(), headers); w.Code != 404 {
			t.Fatalf("new offer for moved member = %d", w.Code)
		}
		if _, err := s.SetGroupLink(f.group.ID, false); err != nil {
			t.Fatal(err)
		}
		if w := request(s, "POST", f.controlPath(), headers); w.Code != 410 {
			t.Fatalf("new offer for closed group = %d", w.Code)
		}
		if w := request(s, "GET", f.direct.LinkPath, nil); w.Body.String() != "one" {
			t.Fatal("a failed offer consumed the single-use link")
		}
	})
}

func TestGroupBatchControlRejectsInvalidRequests(t *testing.T) {
	s, f := newGroupLinkFixture(t, history.ShareLimits{}, []byte("data"))
	for _, tc := range []struct {
		method, suffix, header, origin, body string
		want                                 int
	}{
		{"GET", "", "1", "", "", 405},
		{"POST", "/extra", "1", "", "", 404},
		{"POST", "", "", "", "", 403},
		{"POST", "", "wrong", "", "", 403},
		{"POST", "", "1", "http://unrelated.invalid", "", 403},
		{"POST", "", "1", "", "unexpected", 400},
	} {
		r := httptest.NewRequest(tc.method, f.controlPath()+tc.suffix, strings.NewReader(tc.body))
		r.Header.Set(groupBatchHeader, tc.header)
		r.Header.Set("Origin", tc.origin)
		out := httptest.NewRecorder()
		s.serveHTTP(out, r)
		if out.Code != tc.want || out.Header().Get(groupBatchHeader) != "" || (tc.want == 405 && out.Header().Get("Allow") != "POST") {
			t.Errorf("%+v got %d, headers %v", tc, out.Code, out.Header())
		}
	}
	assertNoGroupDownload(t, s, f)
}
