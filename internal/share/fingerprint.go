package share

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"

	"hakolink/internal/history"
)

const (
	sampleCount = 8
	sampleSize  = 128 << 10
)

// sampleSHA256 reads the whole file up to 1 MiB. Larger files contribute
// eight evenly spaced blocks, including the first and last. Keep these
// offsets stable across releases because history.json stores the result.
func sampleSHA256(file io.ReaderAt, size int64) (string, error) {
	h := sha256.New()
	if size <= sampleCount*sampleSize {
		if _, err := io.CopyN(h, io.NewSectionReader(file, 0, size), size); err != nil {
			return "", err
		}
	} else {
		block := make([]byte, sampleSize)
		const intervals = sampleCount - 1
		span := size - sampleSize
		for i := range int64(sampleCount) {
			// Divide first so the offset fits even for a near-MaxInt64 file.
			offset := span/intervals*i + span%intervals*i/intervals
			if _, err := file.ReadAt(block, offset); err != nil {
				return "", err
			}
			h.Write(block)
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

var ErrSourceChangedDuringCheck = errors.New("校验期间源文件发生了变化")

// Sample the descriptor that will serve the response. Reject a path swap
// or a detectable write during the read.
func fingerprint(file *os.File, info os.FileInfo) (string, error) {
	digest, err := sampleSHA256(file, info.Size())
	if err != nil {
		return "", err
	}
	after, err := os.Stat(file.Name())
	if err != nil {
		return "", err
	}
	if !os.SameFile(info, after) || info.Size() != after.Size() || !info.ModTime().Equal(after.ModTime()) {
		return "", ErrSourceChangedDuringCheck
	}
	return digest, nil
}

// Device numbers and file IDs can change across mounts. A timestamp-only
// edit also permits recovery after the contents have been sampled again.
func matchesSource(saved, current history.File, link history.Link, digest string) bool {
	return saved.Name == current.Name && saved.Size == current.Size &&
		(saved.CreatedAt.IsZero() || saved.CreatedAt.Equal(current.CreatedAt)) &&
		link.SampleSHA256 == digest
}
