// Package uitest provides shared checks for headless desktop rendering tests.
package uitest

import "github.com/egoist/mygo/ui"

func ContainsInk(v *ui.Tester, bounds ui.Rect, want ui.Color) bool {
	frame := v.Image()
	for y := int(bounds.Y); y < int(bounds.Y+bounds.H); y++ {
		for x := int(bounds.X); x < int(bounds.X+bounds.W); x++ {
			pixel := frame.RGBAAt(x, y)
			if pixel.R == want.R && pixel.G == want.G && pixel.B == want.B {
				return true
			}
		}
	}
	return false
}
