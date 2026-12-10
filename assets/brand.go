// Package assets embeds the artwork shared by the desktop and upload page.
package assets

import _ "embed"

//go:embed HakoLink-Lockup.svg
var LockupSVG string

//go:embed HakoLink-Wordmark.svg
var WordmarkSVG string

//go:embed favicon.svg
var FaviconSVG string
