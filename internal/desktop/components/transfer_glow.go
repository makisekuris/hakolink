package components

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	transferGlowPeriod = 10 * time.Second
	transferGlowFPS    = 30
)

// Paint successively narrower, translucent bands against the outside edge.
// Their combined opacity falls off with distance without painting the border.
func transferActivityGlow(card ui.Element, theme *ui.Theme) {
	neutral := theme.TextMuted
	layers := [...]struct {
		width    float32
		gradient ui.ConicGradient
	}{
		{ListInset, transferGlowGradient(neutral, .045)},
		{4, transferGlowGradient(neutral, .075)},
		{2, transferGlowGradient(neutral, .14)},
	}
	card.Shadow(0, 0, ListInset, 0, neutral.Alpha(.14))
	card.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		var angle float32
		if !p.Preferences().ReduceMotion {
			angle = transferGlowAngle(p.Now())
			p.AnimationFrameRate(transferGlowFPS)
		}
		for _, layer := range layers {
			path := transferGlowPath(r, layer.width/2)
			layer.gradient.Angle = angle
			p.StrokePathConicGradient(&path, layer.width, layer.gradient)
		}
	})
}

func transferGlowGradient(neutral ui.Color, peak float32) ui.ConicGradient {
	return ui.ConicGradient{Stops: []ui.GradientStop{
		{Color: ui.Transparent, At: 0},
		{Color: ui.Transparent, At: 200.0 / 360},
		{Color: neutral.Alpha(peak / 2), At: 262.0 / 360},
		{Color: neutral.Alpha(peak), At: 302.0 / 360},
		{Color: neutral.Alpha(peak), At: 312.0 / 360},
		{Color: ui.Transparent, At: 1},
	}}
}

func transferGlowAngle(now time.Time) float32 {
	period := transferGlowPeriod.Milliseconds()
	ms := now.UnixMilli() % period
	if ms < 0 {
		ms += period
	}
	return float32(ms) * 360 / float32(period)
}

func transferGlowPath(r ui.Rect, spread float32) ui.Path {
	outer := ui.Rect{X: r.X - spread, Y: r.Y - spread, W: r.W + 2*spread, H: r.H + 2*spread}
	radius := min(transferCardRadius+spread, min(outer.W, outer.H)/2)
	const curve = 0.55228475
	x0, y0 := outer.X, outer.Y
	x1, y1 := outer.X+outer.W, outer.Y+outer.H

	var path ui.Path
	path.MoveTo(x0+radius, y0).LineTo(x1-radius, y0)
	path.CubeTo(x1-radius+radius*curve, y0, x1, y0+radius-radius*curve, x1, y0+radius)
	path.LineTo(x1, y1-radius)
	path.CubeTo(x1, y1-radius+radius*curve, x1-radius+radius*curve, y1, x1-radius, y1)
	path.LineTo(x0+radius, y1)
	path.CubeTo(x0+radius-radius*curve, y1, x0, y1-radius+radius*curve, x0, y1-radius)
	path.LineTo(x0, y0+radius)
	path.CubeTo(x0, y0+radius-radius*curve, x0+radius-radius*curve, y0, x0+radius, y0)
	path.Close()
	return path
}
