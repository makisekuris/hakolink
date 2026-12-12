package desktop

import (
	"encoding/xml"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/assets"
	"hakolink/internal/desktop/components"
)

const (
	cartonJoinTime = 380 * time.Millisecond
	tapeStart      = cartonJoinTime + 60*time.Millisecond
	tapeDuration   = 260 * time.Millisecond
	sealDuration   = tapeStart + tapeDuration
	dockDuration   = 320 * time.Millisecond
)

type cartonArtwork struct {
	top, bottom, tape *ui.SVG
	tapeBounds        ui.Rect
}

var carton = loadCartonArtwork()

func loadCartonArtwork() cartonArtwork {
	var svg struct {
		XMLName xml.Name `xml:"svg"`
		ViewBox string   `xml:"viewBox,attr"`
		Paths   []struct {
			Data string `xml:"d,attr"`
			Fill string `xml:"fill,attr"`
			Rule string `xml:"fill-rule,attr,omitempty"`
		} `xml:"path"`
	}
	if err := xml.Unmarshal([]byte(assets.IconSVG), &svg); err != nil {
		panic(err)
	}
	paths := svg.Paths
	if len(paths) != 3 {
		panic("HakoLink icon must contain the upper carton, lower carton and tape paths in that order")
	}
	var layers [3]*ui.SVG
	for i, path := range paths {
		if path.Data == "" || path.Fill == "" {
			panic("HakoLink icon path is missing its shape or fill")
		}
		svg.Paths = paths[i : i+1]
		data, err := xml.Marshal(svg)
		if err != nil {
			panic(err)
		}
		layers[i] = ui.MustParseSVG(data)
	}
	return cartonArtwork{layers[0], layers[1], layers[2], ui.MustParsePath(paths[2].Data).Bounds()}
}

type startupMark struct {
	startedAt time.Time
	dock      ui.Rect
	done      bool
}

func (m *startupMark) overlay(c *ui.Context, content, logo ui.Element) {
	if c.Preferences().ReduceMotion {
		m.done = true
		return
	}
	// The first square of the fitted logo contains the carton. Read its
	// current layout on paint so the destination follows title bar and size changes.
	width, height := components.BrandLockup(c.Theme()).Size()
	logo.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		scale := min(r.W/width, r.H/height)
		side := height * scale
		m.dock = ui.Rect{X: r.X + (r.W-width*scale)/2, Y: r.Y + (r.H-side)/2, W: side, H: side}
	})
	content.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputPointerDown || ev.Kind == ui.InputKeyDown {
			m.done = true
		}
	}).DrawOver(m.paint)
}

func (m *startupMark) paint(p *ui.Painter, r ui.Rect) {
	if m.done {
		return
	}
	now := p.Now()
	if m.startedAt.IsZero() {
		m.startedAt = now
	}
	elapsed := now.Sub(m.startedAt)
	if elapsed >= sealDuration+dockDuration {
		m.done = true
		return
	}
	p.AnimationFrame()

	dock := sealProgress(elapsed-sealDuration, dockDuration)
	bg := p.Theme().Background
	p.Fill(r, bg.Alpha(1-dock), 0)
	// Reveal the wordmark with the UI, keeping its own carton covered until
	// the moving carton reaches the same spot.
	p.Fill(m.dock, bg, 0)
	const heroSide = 144
	side := heroSide + (m.dock.W-heroSide)*dock
	startX, startY := r.X+(r.W-heroSide)/2, r.Y+(r.H-heroSide)/2
	x, y := startX+(m.dock.X-startX)*dock, startY+(m.dock.Y-startY)*dock
	// Draw each SVG at its destination size so MyGo rasterizes its edges
	// at the window's device scale throughout the animation.
	scale := side / 24
	offset := (14.0 / 3.0) * scale * (1 - sealProgress(elapsed, cartonJoinTime))
	p.Image(carton.top, ui.Rect{X: x - offset, Y: y, W: side, H: side}, ui.Contain)
	p.Image(carton.bottom, ui.Rect{X: x + offset, Y: y, W: side, H: side}, ui.Contain)

	tape := sealProgress(elapsed-tapeStart, tapeDuration)
	if tape > 0 {
		dst := ui.Rect{X: x, Y: y, W: side, H: side}
		b := carton.tapeBounds
		reveal := dst
		reveal.H = (b.Y + b.H*tape) * scale
		p.Clip(reveal, 0, func() { p.Image(carton.tape, dst, ui.Contain) })
	}
}

func sealProgress(elapsed, duration time.Duration) float32 {
	t := min(1, max(0, float32(elapsed)/float32(duration)))
	return t * t * (3 - 2*t)
}
