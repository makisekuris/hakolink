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
			if busy := request(s, http.MethodPost, controlPath, headers); busy.Code != http.StatusTooManyRequests {
				t.Fatalf("slow download lost its slot: %d", busy.Code)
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
