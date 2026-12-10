package buildinfo

import (
	_ "embed"
	"strings"
)

// VERSION contains the release version followed by the macOS bundle build number.
//
//go:embed VERSION
var release string

var version = strings.Fields(release)[0]

// Version returns the HakoLink release version.
func Version() string {
	return version
}
