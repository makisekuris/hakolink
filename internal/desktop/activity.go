package desktop

import (
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/locales"
	"hakolink/internal/desktop/receive"
	"hakolink/internal/share"
)

type activityLevel uint8

const (
	activityIdle activityLevel = iota
	activityReady
	activityTransferring
)

type transferTabState struct {
	name, status, description string
	level                     activityLevel
}

func transferTabStates(files []share.Share, inbox []share.ReceiveSession) [2]transferTabState {
	shared, downloads := 0, 0
	for _, f := range files {
		if f.Published() {
			shared++
		}
		downloads += len(f.Active)
	}
	open, uploads := 0, 0
	for _, session := range inbox {
		if session.Status == share.ReceiveOpen {
			open++
		}
		uploads += receive.ActiveCount(session.Files)
	}

	out := transferTabState{name: locales.TabsShare(), status: locales.TabsNoShares()}
	switch {
	case downloads > 0:
		out.level = activityTransferring
		out.status = locales.TabsDownloadStatus(shared, downloads)
		out.description = locales.TabsDownloadDetail(shared, downloads)
	case shared > 0:
		out.level = activityReady
		out.status = locales.TabsAvailable(shared)
	}
	in := transferTabState{name: locales.TabsReceive(), status: locales.TabsNoLinks()}
	switch {
	case uploads > 0:
		in.level = activityTransferring
		in.status = locales.TabsReceiving(uploads)
		in.description = locales.TabsReceiveDetail(open, uploads)
	case open > 0:
		in.level = activityReady
		in.status = locales.TabsWaiting(open)
	}
	return [2]transferTabState{out, in}
}

// The highlight is paint-only. A moving line never rebuilds the queue or
// reads its download history, and an off-screen row requests no frames.
func activityLine(c *ui.Context, element ui.Element) {
	t := c.Theme()
	still := c.Preferences().ReduceMotion
	track := t.Border.Mix(t.Accent, .27)
	shine := ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: track, At: 0}, {Color: t.Accent, At: .65}, {Color: track, At: 1},
	}}
	element.DrawOver(func(p *ui.Painter, r ui.Rect) {
		line := ui.Rect{X: r.X + 10, Y: r.Y + 1, W: r.W - 20, H: 2}
		if line.W <= 0 {
			return
		}
		if still {
			p.Fill(line, t.Accent, 1)
			return
		}
		p.Fill(line, track, 1)
		band := line
		band.W = min(line.W*.45, 180)
		phase := float32(p.Now().UnixMilli()%2100) / 2100
		band.X += (line.W+band.W)*phase - band.W
		p.Clip(line, 1, func() { p.FillGradient(band, shine, 1) })
		p.AnimationFrameRate(30)
	})
}
