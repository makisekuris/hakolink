package components

import (
	"github.com/egoist/mygo/ui"

	"hakolink/assets"
)

var (
	brandLight = ui.MustParseSVG([]byte(assets.LockupLightSVG))
	brandDark  = ui.MustParseSVG([]byte(assets.LockupDarkSVG))
)

func BrandLockup(t *ui.Theme) *ui.SVG {
	if t.Dark {
		return brandDark
	}
	return brandLight
}
