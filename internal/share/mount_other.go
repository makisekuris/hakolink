//go:build !darwin && !linux && !windows

package share

import (
	"context"
	"errors"
)

func watchVolumes(context.Context, func(VolumeEvent)) error {
	return errors.ErrUnsupported
}
