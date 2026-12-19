package share

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"hakolink/internal/history"
)

func TestGroupBatchTimeoutOnlyAppliesBeforeDownloadStarts(t *testing.T) {
	s, fixture := newGroupLinkFixture(t, history.ShareLimits{MaxRequests: 1}, []byte("one original"))
	controlPath := fixture.controlPath()
	filePath := groupMemberPath(fixture.group, fixture.member)
	headers := map[string]string{groupBatchHeader: "1"}
	synctest.Test(t, func(t *testing.T) {
		// A browser can block automatic downloads without making a GET.
		blocked := request(s, http.MethodPost, controlPath, headers)
		token := blocked.Header().Get(groupBatchHeader)
		if token == "" || strings.TrimSpace(blocked.Body.String()) != "blocked" {
			t.Fatalf("unclaimed download: %d %q", blocked.Code, blocked.Body)
		}
		if late := request(s, http.MethodGet, filePath+"?batch="+token, nil); late.Code != http.StatusNotFound {
			t.Fatalf("expired ticket returned %d", late.Code)
		}
		assertNoGroupDownload(t, s, fixture)

		control, next := fixture.offer(t, s, t.Context())
		if control.Header().Get(groupBatchHeader) == token {
			t.Fatalf("expected a fresh ticket after timeout: %v", control.Header())
		}
		out := httptest.NewRecorder()
		slow := pausedDownloadHeaders{ResponseWriter: out, pause: func() {
			time.Sleep(3 * groupBatchStartTimeout)
			// A second page can request a ticket, but it cannot take the
			// single-use allowance while the first GET is still in progress.
			other, file := fixture.offer(t, s, t.Context())
			if busy := request(s, http.MethodGet, file, nil); busy.Code != http.StatusConflict {
				t.Fatalf("single-use conflict = %d", busy.Code)
			}
			synctest.Wait()
			if strings.TrimSpace(other.Body.String()) != "failed" || strings.TrimSpace(control.Body.String()) != "" {
				t.Fatalf("wrong recipient notified: first %q, second %q", control.Body, other.Body)
			}
		}}
		s.serveHTTP(slow, httptest.NewRequest(http.MethodGet, next, nil))
		synctest.Wait()
		if out.Body.String() != "one original" || strings.TrimSpace(control.Body.String()) != "sent" {
			t.Fatalf("slow send: %q, control: %q", out.Body, control.Body)
		}
		if after := summaryForPath(t, s, fixture.path); after.UsedRequests != 1 || after.Completed != 1 {
			t.Fatalf("single-use accounting: %+v", after)
		}
	})
}

func TestGroupBatchTimeoutWithdrawsOnlyItsOwnTicket(t *testing.T) {
	s, f := newGroupLinkFixture(t, history.ShareLimits{}, []byte("ok"))
	synctest.Test(t, func(t *testing.T) {
		first, expired := f.offer(t, s, t.Context())
		time.Sleep(groupBatchStartTimeout / 2)
		second, ready := f.offer(t, s, t.Context())
		time.Sleep(groupBatchStartTimeout / 2)
		synctest.Wait()
		if strings.TrimSpace(first.Body.String()) != "blocked" || strings.TrimSpace(second.Body.String()) != "" {
			t.Fatalf("unexpected timeout: first %q, second %q", first.Body, second.Body)
		}
		if got := request(s, "GET", expired, nil); got.Code != http.StatusNotFound {
			t.Fatalf("expired ticket accepted: %d", got.Code)
		}
		got := request(s, "GET", ready, nil)
		synctest.Wait()
		if got.Body.String() != "ok" || strings.TrimSpace(second.Body.String()) != "sent" || len(s.pendingBatch) != 0 {
			t.Fatalf("second ticket lost or leaked: %d %q", got.Code, second.Body)
		}
	})
}
