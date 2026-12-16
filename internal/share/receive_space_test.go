package share

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestReceiveSpaceLimits(t *testing.T) {
	for _, tc := range []struct {
		available uint64
		want      int64
	}{{0, 0}, {7, 7}, {1 << 40, 1 << 40}, {math.MaxUint64, math.MaxInt64}} {
		space := ReceiveSpace{Available: tc.available, Total: math.MaxUint64}
		if got := space.MaxFileBytes(); got != tc.want {
			t.Errorf("maximum on %d available bytes = %d, want %d", tc.available, got, tc.want)
		}
	}
	for _, tc := range []struct {
		available uint64
		limit     int64
		want      ReceiveSpaceSeverity
	}{
		{100, -1, ReceiveSpaceNormal}, {0, 0, ReceiveSpaceNormal}, {0, 1, ReceiveSpaceCritical},
		{100, 80, ReceiveSpaceNormal}, {100, 81, ReceiveSpaceWarning},
		{100, 90, ReceiveSpaceWarning}, {100, 91, ReceiveSpaceCritical},
		{101, 81, ReceiveSpaceWarning}, {101, 91, ReceiveSpaceCritical},
		{10_000_000_000_000_000_000, 8_000_000_000_000_000_001, ReceiveSpaceWarning},
		{10_000_000_000_000_000_000, 9_000_000_000_000_000_001, ReceiveSpaceCritical},
		{math.MaxUint64, math.MaxInt64, ReceiveSpaceNormal},
	} {
		space := ReceiveSpace{Available: tc.available, Total: math.MaxUint64}
		if got := space.Severity(tc.limit); got != tc.want {
			t.Errorf("severity for %d of %d available bytes = %d, want %d", tc.limit, tc.available, got, tc.want)
		}
	}
}

func TestReceiveSpaceDefaultFileBytes(t *testing.T) {
	const gibibyte = 1 << 30
	for _, tc := range []struct {
		name      string
		available uint64
		want      int64
	}{
		{name: "zero", available: 0, want: 0},
		{name: "sub-MiB", available: 1<<20 - 1, want: 1<<20 - 1},
		{name: "below default", available: 10*gibibyte - 1, want: 10*gibibyte - 1},
		{name: "default boundary", available: 10 * gibibyte, want: ReceiveDefaultMaxBytes},
		{name: "above default", available: 10*gibibyte + 1, want: ReceiveDefaultMaxBytes},
		{name: "very large", available: math.MaxUint64, want: ReceiveDefaultMaxBytes},
	} {
		t.Run(tc.name, func(t *testing.T) {
			space := ReceiveSpace{Available: tc.available}
			if got := space.DefaultFileBytes(); got != tc.want {
				t.Fatalf("default on %d available bytes = %d, want %d", tc.available, got, tc.want)
			}
		})
	}
}

func TestReceiveDirectorySpace(t *testing.T) {
	dir := t.TempDir()
	space, err := ReceiveDirectorySpace(dir)
	if err != nil || space.Total == 0 || space.Available > space.Total {
		t.Fatalf("directory space = %+v, %v", space, err)
	}
	path := filepath.Join(dir, "file")
	if _, err := ReceiveDirectorySpace(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing directory: %v", err)
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReceiveDirectorySpace(path); err == nil {
		t.Fatal("reported directory space for a regular file")
	}
}

func TestOpenReceiveUsesDirectorySpace(t *testing.T) {
	dir := t.TempDir()
	space, err := ReceiveDirectorySpace(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("exceeds available space", func(t *testing.T) {
		if space.MaxFileBytes() == math.MaxInt64 {
			t.Skip("every representable limit fits on this volume")
		}
		s := handlerServer(t)
		// The entire volume cannot fit in its remaining space. This also avoids
		// relying on a one-byte difference while other processes use the disk.
		limit := int64(min(space.Total, math.MaxInt64))
		if limit == space.MaxFileBytes() {
			limit++
		}
		path, err := s.OpenReceive(ReceiveOptions{Directory: dir, MaxBytes: limit})
		if path != "" || err == nil || s.ReceiveRevision() != 0 || len(s.ReceiveSnapshot()) != 0 {
			t.Fatalf("over-capacity limit published %q, %v", path, err)
		}
	})
	t.Run("above the default", func(t *testing.T) {
		const limit = ReceiveDefaultMaxBytes + 1
		if space.MaxFileBytes() < limit {
			t.Skip("the test volume has less than 10 GiB available")
		}
		s := handlerServer(t)
		openTestReceive(t, s, ReceiveOptions{Directory: dir, MaxBytes: limit})
		if got := s.ReceiveSnapshot()[0].MaxBytes; got != limit {
			t.Fatalf("per-file limit = %d, want %d", got, limit)
		}
	})
}
