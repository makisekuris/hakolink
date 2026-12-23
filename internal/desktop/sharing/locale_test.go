package sharing

import "github.com/egoist/mygo/i18n"

// Existing interaction tests address controls by their Simplified Chinese names.
func init() {
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
}
