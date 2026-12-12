// Package transferfmt formats transfer measurements for the desktop and terminal.
package transferfmt

import (
	"fmt"
	"math"
)

// Bytes uses the same binary units for byte counts and bytes per second.
func Bytes(value float64) string {
	if value < 1024 {
		return fmt.Sprintf("%.0f B", value)
	}
	units := [...]string{"KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
	value /= 1024
	index := 0
	for value >= 1024 && index < len(units)-1 {
		value /= 1024
		index++
	}
	return fmt.Sprintf("%.1f %s", value, units[index])
}

// ByteSize formats a whole byte count using the same units as a transfer rate.
func ByteSize(n uint64) string {
	return Bytes(float64(n))
}

// Progress gives the fraction for a progress bar and the rounded percentage
// for its label. Receiving all declared bytes completes even an empty file.
func Progress(bytes, total uint64) (fraction float64, percent int) {
	if bytes >= total {
		return 1, 100
	}
	// Large adjacent byte counts can round to the same float. Keep both
	// the accessible value and the printed percentage below completion.
	fraction = min(float64(bytes)/float64(total), math.Nextafter(1, 0))
	return fraction, min(99, int(math.Round(fraction*100)))
}
