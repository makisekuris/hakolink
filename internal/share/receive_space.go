package share

import (
	"math"
	"os"
)

// ReceiveSpace reports bytes available to the receiver and the filesystem's total size.
type ReceiveSpace struct {
	Available, Total uint64
}

// ReceiveDirectorySpace queries the filesystem containing the chosen directory.
func ReceiveDirectorySpace(directory string) (ReceiveSpace, error) {
	info, err := os.Stat(directory)
	if err != nil {
		return ReceiveSpace{}, ReceiveDirectoryError{Kind: ErrReceiveDirectoryRead, Directory: directory, Detail: err}
	}
	if !info.IsDir() {
		return ReceiveSpace{}, ReceiveDirectoryError{Kind: ErrReceiveNotDirectory, Directory: directory}
	}
	space, err := receiveFilesystemSpace(directory)
	if err != nil {
		return ReceiveSpace{}, ReceiveDirectoryError{Kind: ErrReceiveSpaceRead, Directory: directory, Detail: err}
	}
	return space, nil
}

func receiveSpaceFromBlocks(available, total, blockSize uint64) (ReceiveSpace, error) {
	if blockSize == 0 || total > math.MaxUint64/blockSize || available > math.MaxUint64/blockSize {
		return ReceiveSpace{}, ErrReceiveSpaceOverflow
	}
	return ReceiveSpace{Available: available * blockSize, Total: total * blockSize}, nil
}

// MaxFileBytes is the largest per-file limit the receiver can express on this volume.
func (space ReceiveSpace) MaxFileBytes() int64 {
	return int64(min(space.Available, math.MaxInt64))
}

// DefaultFileBytes is the default per-file limit for this volume.
func (space ReceiveSpace) DefaultFileBytes() int64 {
	return min(space.MaxFileBytes(), ReceiveDefaultMaxBytes)
}

type ReceiveSpaceSeverity int

const (
	ReceiveSpaceNormal ReceiveSpaceSeverity = iota
	ReceiveSpaceWarning
	ReceiveSpaceCritical
)

// Severity compares a proposed per-file limit with the bytes currently available.
func (space ReceiveSpace) Severity(limitBytes int64) ReceiveSpaceSeverity {
	if limitBytes <= 0 {
		return ReceiveSpaceNormal
	}
	// Divide first to keep the thresholds exact over the full uint64 range.
	threshold := func(tenths uint64) uint64 {
		return space.Available/10*tenths + space.Available%10*tenths/10
	}
	switch {
	case uint64(limitBytes) > threshold(9):
		return ReceiveSpaceCritical
	case uint64(limitBytes) > threshold(8):
		return ReceiveSpaceWarning
	default:
		return ReceiveSpaceNormal
	}
}
