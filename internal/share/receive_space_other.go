//go:build !darwin && !linux && !windows

package share

import "errors"

func receiveFilesystemSpace(string) (ReceiveSpace, error) {
	return ReceiveSpace{}, errors.ErrUnsupported
}
