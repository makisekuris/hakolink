// Package assets embeds the artwork shared by the desktop and upload page.
package assets

import _ "embed"

//go:embed Web/HakoLink-Lockup-Light.svg
var LockupLightSVG string

//go:embed Web/HakoLink-Lockup-Dark.svg
var LockupDarkSVG string

//go:embed Web/HakoLink-Icon.svg
var IconSVG string

//go:embed Web/favicon.svg
var FaviconSVG string
