package share

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"testing"
	"time"

	"hakolink/internal/history"
)

type sampledFile struct {
	io.ReaderAt
	read int
}

func (s *sampledFile) ReadAt(p []byte, off int64) (int, error) {
	n, err := s.ReaderAt.ReadAt(p, off)
	s.read += n
	return n, err
}

func TestSampleSHA256(t *testing.T) {
	const limit = 1 << 20
	for _, size := range []int{0, 1, limit - 1, limit, limit + 1, 9*limit + 19} {
		data := bytes.Repeat([]byte{42}, size)
		file := &sampledFile{ReaderAt: bytes.NewReader(data)}
		sum, err := sampleSHA256(file, int64(size))
		if err != nil || file.read != min(size, limit) {
			t.Fatalf("%d-byte file: read %d bytes, error %v", size, file.read, err)
		}
		if want := fmt.Sprintf("%x", sha256.Sum256(data[:file.read])); sum != want {
			t.Fatalf("%d-byte file: got %s, want %s", size, sum, want)
		}
		if size > limit {
			for _, offset := range []int{0, size / 7, size - 1} {
				data[offset]++
				changed, err := sampleSHA256(file, int64(size))
				if err != nil || changed == sum {
					t.Errorf("missed change at offset %d of %d: %v", offset, size, err)
				}
				data[offset]--
			}
		}
	}
	if _, err := sampleSHA256(bytes.NewReader(nil), 5); err == nil {
		t.Fatal("accepted truncated sample")
	}
}

func TestRestoreIdentity(t *testing.T) {
	saved := history.File{Name: "original", Size: 1, Identity: "old", CreatedAt: time.Now(), ModifiedAt: time.Now()}
	link := history.Link{SampleSHA256: "same"}
	current := saved
	current.Identity = "new device and inode"
	current.ModifiedAt = current.ModifiedAt.Add(time.Hour)
	if !matchesSource(saved, current, link, "same") {
		t.Fatal("device or modification timestamp alone blocked recovery")
	}
	if matchesSource(saved, current, link, "changed") {
		t.Fatal("accepted different contents")
	}
	for _, change := range []func(*history.File){
		func(f *history.File) { f.Name = "other" },
		func(f *history.File) { f.Size++ },
		func(f *history.File) { f.CreatedAt = f.CreatedAt.Add(time.Second) },
	} {
		other := current
		change(&other)
		if matchesSource(saved, other, link, "same") {
			t.Fatalf("accepted different source %+v", other)
		}
	}
}
