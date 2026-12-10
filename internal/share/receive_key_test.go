package share

import (
	"testing"
	"testing/cryptotest"
	"testing/synctest"
	"time"
)

func TestOpenReceiveRejectsInvalidKeys(t *testing.T) {
	s := handlerServer(t)
	options := ReceiveOptions{Directory: t.TempDir(), MaxBytes: 1}
	for _, key := range []string{"abc", "12345", "a/b9", "x-y0", "a_bc", "é12", "１２３４", " aB12 ", "    "} {
		options.Key = key
		if path, err := s.OpenReceive(options); err == nil || path != "" {
			t.Errorf("opening with key %q returned %q, %v", key, path, err)
		}
	}
	if s.ReceiveRevision() != 0 || len(s.ReceiveSnapshot()) != 0 {
		t.Fatal("an invalid key published a session")
	}
}

func TestReceiveKeyStaysReservedForServerLifetime(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		s := handlerServer(t)
		options := ReceiveOptions{Directory: dir, Key: "0000", Lifetime: time.Minute, MaxBytes: 1}
		path := openTestReceive(t, s, options)
		checkReserved := func(state string) {
			t.Helper()
			revision := s.ReceiveRevision()
			if got, err := s.OpenReceive(options); err == nil || got != "" {
				t.Fatalf("reused %s link %q: %q, %v", state, path, got, err)
			}
			if s.ReceiveRevision() != revision {
				t.Fatalf("duplicate key changed the %s session", state)
			}
		}
		checkReserved("open")
		s.CloseReceive(path)
		checkReserved("closed")
		time.Sleep(options.Lifetime)
		checkReserved("expired")
		s.RemoveReceive(path)
		checkReserved("removed")
		if s.SetReceiveOpen(path, true) || len(s.ReceiveSnapshot()) != 0 {
			t.Fatal("a removed key restored its session")
		}
		if next := openTestReceive(t, handlerServer(t), options); next != path {
			t.Fatalf("custom path on a new server = %q, want %q", next, path)
		}
	})
}

func TestGeneratedReceiveKeySkipsRemovedPath(t *testing.T) {
	s := handlerServer(t)
	options := ReceiveOptions{Directory: t.TempDir(), MaxBytes: 1}
	cryptotest.SetGlobalRandom(t, 1)
	first := openTestReceive(t, s, options)
	s.RemoveReceive(first)
	cryptotest.SetGlobalRandom(t, 1) // The generator draws the removed key first.
	if second := openTestReceive(t, s, options); second == first {
		t.Fatalf("generated a previously issued path %q", first)
	}
}
