package desktop

import (
	"log"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hakolink/assets"
)

var (
	brandLight = ui.MustParseSVG([]byte(assets.LockupLightSVG))
	brandDark  = ui.MustParseSVG([]byte(assets.LockupDarkSVG))
)

func brandLockup(t *ui.Theme) *ui.SVG {
	if t.Dark {
		return brandDark
	}
	return brandLight
}

func (a *application) updateAppIcon() {
	source, icon := mygo.ThemeLight, assets.AppIconLightPNG
	if mygo.Theme.IsDark() {
		source, icon = mygo.ThemeDark, assets.AppIconDarkPNG
	}
	if source == a.appIconSource {
		return
	}
	var err error
	if runtime.GOOS == "darwin" {
		err = mygo.App.Dock.SetIcon(icon)
	} else {
		err = a.window.SetIcon(icon)
	}
	if err != nil {
		log.Printf("set HakoLink app icon: %v", err)
		return
	}
	a.appIconSource = source
}
