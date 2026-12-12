package share

import (
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestOpenReceiveRejectsInvalidOptions(t *testing.T) {
	s := handlerServer(t)
	dir := t.TempDir()
	for _, tc := range []struct {
		directory string
		lifetime  time.Duration
		maxBytes  int64
	}{
		{"relative", time.Minute, 1}, {filepath.Join(dir, "missing"), time.Minute, 1},
		{dir, -time.Second, 1}, {dir, time.Minute, 0}, {dir, time.Minute, -1},
	} {
		options := ReceiveOptions{Directory: tc.directory, Lifetime: tc.lifetime, MaxBytes: tc.maxBytes}
		if path, err := s.OpenReceive(options); path != "" || err == nil {
			t.Errorf("opening with %+v returned %q, %v", options, path, err)
		}
	}
	if s.ReceiveRevision() != 0 || len(s.ReceiveSnapshot()) != 0 {
		t.Fatal("an invalid configuration published a session")
	}
}

func TestReceiveLinkWithoutExpiry(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		s := handlerServer(t)
		path := openTestReceive(t, s, ReceiveOptions{Directory: dir, MaxBytes: 10})
		revision := s.ReceiveRevision()
		time.Sleep(365 * 24 * time.Hour)
		row := s.ReceiveSnapshot()[0]
		if !row.ExpiresAt.IsZero() || row.Status != ReceiveOpen || len(s.Links(path)) == 0 || s.ReceiveRevision() != revision {
			t.Fatalf("link after a year = %+v", row)
		}
		if got := receiveRequest(s, "GET", path, nil).Code; got != 200 {
			t.Fatalf("page after a year = %d", got)
		}
		target := path + "?name=file"
		if got := receiveRequest(s, "POST", target, strings.NewReader("hello")).Code; got != 201 {
			t.Fatalf("upload after a year = %d", got)
		}
		s.CloseReceive(path)
		if got := receiveRequest(s, "POST", target, strings.NewReader("again")).Code; got != 404 || s.ReceiveSnapshot()[0].Status != ReceiveRevoked {
			t.Fatalf("upload after closing = %d, session %+v", got, s.ReceiveSnapshot()[0])
		}
	})
}

func TestSetReceiveOpenPreservesPathAndDeadline(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		s := handlerServer(t)
		path := openTestReceive(t, s, ReceiveOptions{
			Directory: dir, Lifetime: 5 * time.Minute, MaxBytes: 1024,
		})
		initial := s.ReceiveSnapshot()[0]
		deadline := initial.ExpiresAt

		if !s.SetReceiveOpen(path, false) || !s.SetReceiveOpen(path, false) {
			t.Fatal("closing an open or already closed link was not successful")
		}
		closed := s.ReceiveSnapshot()[0]
		if closed.LinkPath != path || closed.Status != ReceiveRevoked || !closed.ExpiresAt.Equal(deadline) || s.Links(path) != nil {
			t.Fatalf("closed link changed its identity or remained available: %+v", closed)
		}
		if got := receiveRequest(s, "GET", path, nil).Code; got != 404 {
			t.Fatalf("GET through closed link = %d", got)
		}
		if got := receiveRequest(s, "POST", path+"?name=closed", strings.NewReader("data")).Code; got != 404 {
			t.Fatalf("POST through closed link = %d", got)
		}

		time.Sleep(time.Minute)
		if !s.SetReceiveOpen(path, true) {
			t.Fatal("closed link did not reopen before its deadline")
		}
		reopened := s.ReceiveSnapshot()[0]
		if reopened.LinkPath != path || reopened.Status != ReceiveOpen || !reopened.ExpiresAt.Equal(deadline) {
			t.Fatalf("reopened link changed its identity or deadline: %+v", reopened)
		}
		if got := receiveRequest(s, "POST", path+"?name=before-deadline", strings.NewReader("data")).Code; got != 201 {
			t.Fatalf("upload through reopened link = %d", got)
		}

		if !s.SetReceiveOpen(path, false) {
			t.Fatal("closing reopened link failed")
		}
		time.Sleep(time.Until(deadline) + time.Nanosecond)
		if s.SetReceiveOpen(path, true) {
			t.Fatal("expired link reopened")
		}
		expired := s.ReceiveSnapshot()[0]
		if expired.LinkPath != path || expired.Status != ReceiveExpired || s.Links(path) != nil {
			t.Fatalf("expired link state = %+v", expired)
		}
	})
}

func TestRenewReceiveReopensExpiredLinkWithNewLifetime(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		s := handlerServer(t)
		path := openTestReceive(t, s, ReceiveOptions{
			Directory: dir, Key: "Ab09", Lifetime: time.Minute, MaxBytes: 1024,
		})
		if s.RenewReceive(path, -time.Second) {
			t.Fatal("renewed an active link with a negative lifetime")
		}
		if s.RenewReceive(path, time.Minute) {
			t.Fatal("renewed an active link before its deadline")
		}

		time.Sleep(time.Minute)
		if s.Links(path) != nil {
			t.Fatal("expired receive link remained published")
		}
		revision := s.ReceiveRevision()
		renewedAt := time.Now()
		if !s.RenewReceive(path, 30*time.Minute) {
			t.Fatal("expired receive link did not renew")
		}
		row := s.ReceiveSnapshot()[0]
		if row.LinkPath != path || row.Status != ReceiveOpen || len(s.Links(path)) == 0 ||
			row.ExpiresAt.Before(renewedAt.Add(30*time.Minute)) ||
			row.ExpiresAt.After(time.Now().Add(30*time.Minute)) || s.ReceiveRevision() != revision+1 {
			t.Fatalf("renewed receive link = %+v, revision %d", row, s.ReceiveRevision())
		}
		if got := receiveRequest(s, "GET", path, nil).Code; got != 200 {
			t.Fatalf("GET through renewed link = %d", got)
		}
		if got := receiveRequest(s, "POST", path+"?name=renewed", strings.NewReader("data")).Code; got != 201 {
			t.Fatalf("POST through renewed link = %d", got)
		}

		time.Sleep(30 * time.Minute)
		if s.ReceiveSnapshot()[0].Status != ReceiveExpired {
			t.Fatal("renewed link did not expire at its new deadline")
		}
		if !s.RenewReceive(path, 0) {
			t.Fatal("expired link did not renew without an expiry")
		}
		row = s.ReceiveSnapshot()[0]
		if row.LinkPath != path || row.Status != ReceiveOpen || !row.ExpiresAt.IsZero() || len(row.Files) != 1 || len(s.Links(path)) == 0 {
			t.Fatalf("non-expiring renewed link = %+v", row)
		}
		if got := receiveRequest(s, "POST", path+"?name=no-expiry", strings.NewReader("ok")).Code; got != 201 {
			t.Fatalf("POST through non-expiring renewed link = %d", got)
		}
	})
}

func TestRenewReceivePreservesAcceptedTransfer(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		s := handlerServer(t)
		started := make(chan ReceivedFile, 1)
		path := openTestReceive(t, s, ReceiveOptions{
			Directory: dir, Lifetime: time.Minute, MaxBytes: 1024,
			OnStart: func(file ReceivedFile) { started <- file },
		})

		reader, writer := io.Pipe()
		result := make(chan *httptest.ResponseRecorder, 1)
		go func() { result <- receiveRequest(s, "POST", path+"?name=active.txt", reader) }()
		synctest.Wait()
		if _, err := io.WriteString(writer, "before"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		admitted := <-started
		live := s.ReceiveSnapshot()[0]
		if len(live.Files) != 1 || live.Files[0].ID != admitted.ID || live.Files[0].Status != ReceiveActive {
			t.Fatalf("active transfer before expiry = %+v", live)
		}

		time.Sleep(time.Minute)
		if s.ReceiveSnapshot()[0].Status != ReceiveExpired {
			t.Fatal("active receive link did not expire")
		}
		if !s.RenewReceive(path, 30*time.Minute) {
			t.Fatal("expired receive link with an active transfer did not renew")
		}
		row := s.ReceiveSnapshot()[0]
		if row.LinkPath != path || row.Status != ReceiveOpen || len(row.Files) != 1 ||
			row.Files[0].ID != admitted.ID || row.Files[0].Status != ReceiveActive || row.Files[0].Bytes != int64(len("before")) {
			t.Fatalf("active transfer after renewal = %+v", row)
		}
		if got := receiveRequest(s, "POST", path+"?name=renewed.txt", strings.NewReader("after")).Code; got != 201 {
			t.Fatalf("new upload through renewed link = %d", got)
		}

		if _, err := io.WriteString(writer, " after"); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if got := (<-result).Code; got != 201 {
			t.Fatalf("accepted upload after renewal = %d", got)
		}
		files := s.ReceiveSnapshot()[0].Files
		if len(files) != 2 {
			t.Fatalf("transfer history after renewal = %+v", files)
		}
		var active, renewed ReceivedFile
		for _, file := range files {
			switch file.Name {
			case "active.txt":
				active = file
			case "renewed.txt":
				renewed = file
			}
		}
		if active.ID != admitted.ID || active.Status != ReceiveSaved || active.Bytes != int64(len("before after")) ||
			renewed.Status != ReceiveSaved || renewed.Bytes != int64(len("after")) {
			t.Fatalf("transfer history after renewal = %+v", files)
		}
	})
}

func TestRemoveReceiveDrainsAcceptedRejectsPendingAndIsolatesSessions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := handlerServer(t)
		removedDir, otherDir := t.TempDir(), t.TempDir()
		started := make(chan ReceivedFile, 1)
		removedPath := openTestReceive(t, s, ReceiveOptions{
			Directory: removedDir, MaxBytes: 1024,
			OnStart: func(file ReceivedFile) { started <- file },
		})
		otherPath := openTestReceive(t, s, ReceiveOptions{Directory: otherDir, MaxBytes: 1024})

		activeReader, activeWriter := io.Pipe()
		activeResult := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			activeResult <- receiveRequest(s, "POST", removedPath+"?name=active.txt", activeReader)
		}()
		synctest.Wait()
		if _, err := io.WriteString(activeWriter, "before"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		file := <-started
		if file.Name != "active.txt" {
			t.Fatalf("admitted file = %+v", file)
		}

		pendingReader, pendingWriter := io.Pipe()
		pendingResult := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			pendingResult <- receiveRequest(s, "POST", removedPath+"?name=pending.txt", pendingReader)
		}()
		synctest.Wait()

		s.RemoveReceive(removedPath)
		s.RemoveReceive(removedPath) // Idempotent removal must not affect the other session.
		if s.SetReceiveOpen(removedPath, true) || s.Links(removedPath) != nil {
			t.Fatal("removed receive link remained available")
		}
		rows := s.ReceiveSnapshot()
		if len(rows) != 1 || rows[0].LinkPath != otherPath || len(rows[0].Files) != 0 {
			t.Fatalf("removing one session changed the other: %+v", rows)
		}

		if _, err := io.WriteString(pendingWriter, "late"); err != nil {
			t.Fatal(err)
		}
		if err := pendingWriter.Close(); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if got := (<-pendingResult).Code; got != 404 {
			t.Fatalf("pending upload after removal = %d", got)
		}

		if _, err := io.WriteString(activeWriter, " after"); err != nil {
			t.Fatal(err)
		}
		if err := activeWriter.Close(); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if got := (<-activeResult).Code; got != 201 {
			t.Fatalf("accepted upload after removal = %d", got)
		}
		if data, err := os.ReadFile(filepath.Join(removedDir, "active.txt")); err != nil || string(data) != "before after" {
			t.Fatalf("accepted file after removal = %q, %v", data, err)
		}
		if got := receiveRequest(s, "POST", removedPath+"?name=after", strings.NewReader("nope")).Code; got != 404 {
			t.Fatalf("new upload through removed link = %d", got)
		}
		if got := receiveRequest(s, "POST", otherPath+"?name=other", strings.NewReader("kept")).Code; got != 201 {
			t.Fatalf("upload through retained link = %d", got)
		}
		rows = s.ReceiveSnapshot()
		if len(rows) != 1 || rows[0].LinkPath != otherPath || len(rows[0].Files) != 1 || rows[0].Files[0].Name != "other" {
			t.Fatalf("removed completion or retained session state = %+v", rows)
		}
	})
}

func TestReceiveSessionsIsolateUploads(t *testing.T) {
	s := handlerServer(t)
	short := ReceiveOptions{Directory: t.TempDir(), Key: "Ab09", Lifetime: 5 * time.Minute, MaxBytes: 4}
	long := ReceiveOptions{Directory: t.TempDir(), Key: "ab09", Lifetime: 2 * time.Hour, MaxBytes: 8}
	before := time.Now()
	first := openTestReceive(t, s, short)
	second := openTestReceive(t, s, long)
	after := time.Now()
	if first != "/r/Ab09" || second != "/r/ab09" {
		t.Fatalf("custom receive paths = %q, %q", first, second)
	}

	rows := s.ReceiveSnapshot()
	if len(rows) != 2 || rows[0].LinkPath != second || rows[1].LinkPath != first || first == second {
		t.Fatalf("new links = %+v", rows)
	}
	for i, opts := range []ReceiveOptions{long, short} {
		row := rows[i]
		if row.Status != ReceiveOpen || row.Directory != opts.Directory || row.MaxBytes != opts.MaxBytes ||
			row.ExpiresAt.Before(before.Add(opts.Lifetime)) || row.ExpiresAt.After(after.Add(opts.Lifetime)) || len(s.Links(row.LinkPath)) == 0 {
			t.Fatalf("link settings = %+v, options %+v", row, opts)
		}
		page := receiveRequest(s, "GET", row.LinkPath, nil)
		if page.Code != 200 || !strings.Contains(page.Body.String(), fmt.Sprintf(`data-max-bytes="%d"`, opts.MaxBytes)) {
			t.Fatalf("page for %q did not show its file size limit", row.LinkPath)
		}
	}

	for _, tc := range []struct {
		path, name string
		body       io.Reader
		status     int
	}{
		{first, "shared.txt", strings.NewReader("1234"), 201},
		{first, "declared", strings.NewReader("12345"), 413},
		{second, "shared.txt", strings.NewReader("12345678"), 201},
		{first, "streamed", io.MultiReader(strings.NewReader("12"), strings.NewReader("345")), 413},
	} {
		if got := receiveRequest(s, "POST", tc.path+"?name="+tc.name, tc.body).Code; got != tc.status {
			t.Fatalf("upload %s through %q = %d, want %d", tc.name, tc.path, got, tc.status)
		}
	}
	rows = s.ReceiveSnapshot()
	if len(rows[0].Files) != 1 || len(rows[1].Files) != 2 {
		t.Fatalf("session file histories = %+v", rows)
	}
	streamed := rows[1].Files[0]
	if streamed.Name != "streamed" || streamed.Total != -1 || streamed.Bytes != 2 || streamed.Status != ReceiveFailed || streamed.Error == "" {
		t.Fatalf("oversized unknown-length upload = %+v", streamed)
	}
	large, small := rows[0].Files[0], rows[1].Files[1]
	if large.ID == small.ID || streamed.ID == small.ID || streamed.ID == large.ID || small.ID == 0 {
		t.Fatalf("transfer IDs = %d, %d, %d", large.ID, small.ID, streamed.ID)
	}
	for _, tc := range []struct {
		file            ReceivedFile
		directory, body string
	}{{large, long.Directory, "12345678"}, {small, short.Directory, "1234"}} {
		file := tc.file
		if file.SavedName != "shared.txt" || file.Directory != tc.directory || file.Bytes != int64(len(tc.body)) || file.Total != file.Bytes || file.Status != ReceiveSaved {
			t.Fatalf("saved transfer = %+v", file)
		}
		bytes, err := os.ReadFile(filepath.Join(file.Directory, file.SavedName))
		if err != nil || string(bytes) != tc.body {
			t.Fatalf("saved file = %q, %v", bytes, err)
		}
		entries, err := os.ReadDir(file.Directory)
		if err != nil || len(entries) != 1 {
			t.Fatalf("directory after uploads = %v, %v", entries, err)
		}
	}
	rows[0].Files[0].Name = "mutated snapshot"
	if s.ReceiveSnapshot()[0].Files[0].Name != "shared.txt" {
		t.Fatal("snapshot exposes a live transfer record")
	}

	revision := s.ReceiveRevision()
	s.CloseReceive(first + "/extra")
	s.CloseReceive(first)
	s.CloseReceive(first)
	if got := s.ReceiveRevision(); got != revision+1 {
		t.Fatalf("single revocation changed revision %d to %d", revision, got)
	}
	for range maxReceiveMisses + 1 {
		if got := receiveRequest(s, "GET", first, nil).Code; got != 404 {
			t.Fatalf("revoked page = %d", got)
		}
	}
	if got := receiveRequest(s, "POST", second+"?name=still-open", strings.NewReader("ok")).Code; got != 201 {
		t.Fatalf("active session after revocation = %d", got)
	}
	rows = s.ReceiveSnapshot()
	if rows[0].Status != ReceiveOpen || rows[1].Status != ReceiveRevoked || len(rows[1].Files) != 2 {
		t.Fatalf("after revocation = %+v", rows)
	}
}

func TestReceiveSessionsHaveSeparateConcurrentRequestLimits(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		s := handlerServer(t)
		options := ReceiveOptions{Directory: dir, MaxBytes: 1024}
		first := openTestReceive(t, s, options)
		options.Lifetime = ReceiveLinkLifetime
		second := openTestReceive(t, s, options)
		var writers [maxReceiveRequests]*io.PipeWriter
		var results [maxReceiveRequests]chan int
		for i := range writers {
			reader, writer := io.Pipe()
			writers[i], results[i] = writer, make(chan int, 1)
			go func() { results[i] <- receiveRequest(s, "POST", first+"?name=file", reader).Code }()
		}
		synctest.Wait()
		if got := receiveRequest(s, "POST", first+"?name=extra", strings.NewReader("x")).Code; got != 429 {
			t.Fatalf("fifth concurrent request = %d", got)
		}
		if got := receiveRequest(s, "POST", second+"?name=other", strings.NewReader("x")).Code; got != 201 {
			t.Fatalf("first upload on another link = %d", got)
		}
		if _, err := io.WriteString(writers[0], "started"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		s.CloseReceive(first)
		if rows := s.ReceiveSnapshot(); len(rows[1].Files) != 1 || rows[1].Files[0].Bytes != 7 || rows[1].Files[0].Status != ReceiveActive {
			t.Fatalf("active transfer after revocation = %+v", rows)
		}
		for i, writer := range writers {
			// Include a pending empty file whose EOF arrives after revocation.
			if i != len(writers)-1 {
				if _, err := io.WriteString(writer, " after"); err != nil {
					t.Fatal(err)
				}
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			want := 404
			if i == 0 {
				want = 201
			}
			if got := <-results[i]; got != want {
				t.Fatalf("upload %d after revocation = %d, want %d", i, got, want)
			}
		}
		files := s.ReceiveSnapshot()[1].Files
		if len(files) != 1 || files[0].Bytes != 13 || files[0].Status != ReceiveSaved {
			t.Fatalf("finished transfer on revoked link = %+v", files)
		}
	})
}

type receiveDeadlineRecorder struct {
	*httptest.ResponseRecorder
	conn net.Conn
}

func (w receiveDeadlineRecorder) SetReadDeadline(t time.Time) error { return w.conn.SetReadDeadline(t) }

func TestReceiveFirstByteDeadline(t *testing.T) {
	for _, tc := range []struct {
		name              string
		lifetime, elapsed time.Duration
		code              int
		status            ReceiveSessionStatus
	}{
		{"link expires", time.Minute, time.Minute, 404, ReceiveExpired},
		{"body idle", time.Hour, receiveReadTimeout, 408, ReceiveOpen},
		{"body idle on a link without expiry", 0, receiveReadTimeout, 408, ReceiveOpen},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			synctest.Test(t, func(t *testing.T) {
				s := handlerServer(t)
				start := time.Now()
				path := openTestReceive(t, s, ReceiveOptions{Directory: dir, Lifetime: tc.lifetime, MaxBytes: 1})
				reader, writer := net.Pipe()
				defer reader.Close()
				defer writer.Close()
				r := httptest.NewRequest("POST", path+"?name=idle", reader)
				r.Header.Set("Content-Type", "application/octet-stream")
				w := receiveDeadlineRecorder{httptest.NewRecorder(), reader}
				s.serveHTTP(w, r)
				state := s.ReceiveSnapshot()[0]
				if w.Code != tc.code || time.Since(start) != tc.elapsed || state.Status != tc.status || len(state.Files) != 0 {
					t.Fatalf("idle request returned %d after %v, session %+v", w.Code, time.Since(start), state)
				}
			})
		})
	}
}
