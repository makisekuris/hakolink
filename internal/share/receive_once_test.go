package share

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"hakolink/internal/lan"
)

func TestReceiveOnceAcrossListeners(t *testing.T) {
	s := startTestServer(t, []lan.Address{secondTestAddress(t)}, 0)
	client := &http.Client{Transport: &http.Transport{}, Timeout: 5 * time.Second}
	t.Cleanup(client.CloseIdleConnections)
	other := make(chan string, 1)
	path := openTestReceive(t, s, ReceiveOptions{
		Directory: t.TempDir(), MaxBytes: 4, Once: true,
		OnStart: func(file ReceivedFile) {
			if file.Name != "first" {
				t.Errorf("unexpected admission for %q", file.Name)
				return
			}
			// The first upload has a reservation but has not written to disk.
			resp, err := client.Post(<-other, "application/octet-stream", strings.NewReader("x"))
			if err != nil {
				t.Error(err)
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusConflict {
				t.Errorf("competing upload = %d", resp.StatusCode)
			}
		},
	})
	links := s.Links(path)
	if len(links) != 2 {
		t.Fatalf("links = %+v, bind failures = %v", links, s.BindFailures())
	}
	other <- links[1].URL + "?name=second"
	resp, err := client.Post(links[0].URL+"?name=first", "application/octet-stream", strings.NewReader("data"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	var receipt struct {
		Name      string
		SizeBytes int64
	}
	if err != nil || resp.StatusCode != http.StatusCreated || resp.ContentLength != int64(len(body)) ||
		json.Unmarshal(body, &receipt) != nil || receipt.Name != "first" || receipt.SizeBytes != 4 {
		t.Fatalf("receipt = %d, length %d, %q, %v", resp.StatusCode, resp.ContentLength, body, err)
	}
	row := s.ReceiveSnapshot()[0]
	if row.Status != ReceiveRevoked || len(row.Files) != 1 || row.Files[0].Status != ReceiveSaved || s.Links(path) != nil {
		t.Fatalf("session after save = %+v", row)
	}
}

func TestReceiveOnceReservesAtFirstByteAndClosesAtSave(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := handlerServer(t)
		path := openTestReceive(t, s, ReceiveOptions{
			Directory: t.TempDir(), Lifetime: time.Minute, MaxBytes: 4, Once: true,
		})
		pending, late := io.Pipe()
		defer late.Close()
		pendingResult := make(chan int, 1)
		go func() { pendingResult <- receiveRequest(s, "POST", path+"?name=pending", pending).Code }()
		synctest.Wait()

		body, first := io.Pipe()
		result := make(chan *httptest.ResponseRecorder, 1)
		go func() { result <- receiveRequest(s, "POST", path+"?name=first", body) }()
		if _, err := io.WriteString(first, "data"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if got := receiveRequest(s, "POST", path+"?check=empty&size=0", nil).Code; got != 204 {
			t.Errorf("check during upload = %d", got)
		}
		if got := receiveRequest(s, "POST", path+"?name=empty", nil).Code; got != 409 {
			t.Errorf("competing empty upload = %d", got)
		}
		if err := first.Close(); err != nil {
			t.Fatal(err)
		}
		if w := <-result; w.Code != 201 {
			t.Fatalf("first receipt = %d, %s", w.Code, w.Body)
		}
		if _, err := io.WriteString(late, "x"); err != nil {
			t.Fatal(err)
		}
		if got := <-pendingResult; got != 404 {
			t.Fatalf("first byte after save = %d", got)
		}
		if s.SetReceiveOpen(path, true) || receiveRequest(s, "POST", path+"?name=next", nil).Code != 404 {
			t.Fatal("saved session reopened")
		}
		time.Sleep(time.Minute)
		if s.RenewReceive(path, 0) || len(s.ReceiveSnapshot()[0].Files) != 1 {
			t.Fatalf("session after deadline = %+v", s.ReceiveSnapshot()[0])
		}
	})
}

func TestReceiveOnceRetriesFailedUploadWithEmptyFile(t *testing.T) {
	s := handlerServer(t)
	dir := t.TempDir()
	path := openTestReceive(t, s, ReceiveOptions{Directory: dir, MaxBytes: 4, Once: true})
	for _, tc := range []struct {
		query string
		body  io.Reader
		code  int
	}{
		{"?check=file&size=4", nil, 204},
		{"?name=..", strings.NewReader("x"), 400},
		{"?name=large", strings.NewReader("12345"), 413},
		{"?name=broken", iotest.ErrReader(io.ErrUnexpectedEOF), 400},
	} {
		if got := receiveRequest(s, "POST", path+tc.query, tc.body).Code; got != tc.code {
			t.Fatalf("%s = %d, want %d", tc.query, got, tc.code)
		}
	}
	if files := s.ReceiveSnapshot()[0].Files; len(files) != 0 {
		t.Fatalf("checks and rejections created records = %+v", files)
	}
	interrupted := io.MultiReader(strings.NewReader("x"), iotest.ErrReader(io.ErrUnexpectedEOF))
	if got := receiveRequest(s, "POST", path+"?name=file", interrupted).Code; got != 400 {
		t.Fatalf("interrupted upload = %d", got)
	}
	if got := receiveRequest(s, "POST", path+"?name=file", nil).Code; got != 201 {
		t.Fatalf("empty retry = %d", got)
	}
	row := s.ReceiveSnapshot()[0]
	if row.Status != ReceiveRevoked || len(row.Files) != 2 || row.Files[0].Status != ReceiveSaved ||
		row.Files[0].Bytes != 0 || row.Files[1].Status != ReceiveFailed || row.Files[1].Bytes != 1 {
		t.Fatalf("session after retry = %+v", row)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != "file" {
		t.Fatalf("directory after retry = %v, %v", entries, err)
	}
}
