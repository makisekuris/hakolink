package desktop

import (
	"bytes"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/assets"
	"hakolink/internal/desktop/components"
)

func TestSealedHeroMatchesNativeSVGResolution(t *testing.T) {
	const width, height, side = 720, 520, 144
	icon := ui.MustParseSVG([]byte(assets.IconSVG))
	for _, scale := range []float32{1, 2} {
		view := ui.NewTester((&application{startupMark: &startupMark{}}).view, width, height)
		view.SetScale(scale)
		view.Advance(sealDuration)
		reference := ui.Render(func(c *ui.Context) {
			ui.Box(c).Fill().Background(components.Theme(ui.LightTheme()).Background).Draw(func(p *ui.Painter, r ui.Rect) {
				p.Image(icon, ui.Rect{X: (r.W - side) / 2, Y: (r.H - side) / 2, W: side, H: side}, ui.Contain)
			})
		}, width, height, scale)
		if !bytes.Equal(view.Image().Pix, reference.Pix) {
			t.Fatalf("sealed carton differs from the original SVG at %gx display scale", scale)
		}
	}
}

func TestStartupMarkAnimation(t *testing.T) {
	const width, height = 550, 420
	brown, tape := ui.Hex("#9F6844"), ui.Hex("#EDC391")
	base := ui.NewTester((&application{}).view, width, height)
	active := ui.NewTester((&application{startupMark: &startupMark{}}).view, width, height)
	heading, ok := base.AccessByRole(ui.RoleHeading, appName)
	if !ok {
		t.Fatal("normal UI is missing the HakoLink heading")
	}

	first := startupInk(active, brown)
	if first.Empty() || !startupCentered(first, width, height) || startupOverlaps(first, heading.Bounds) ||
		!startupAllColor(active.Image(), heading.Bounds, components.Theme(ui.LightTheme()).Background) {
		t.Fatalf("startup hero should be centered, isolated and wordmark-free: %v, heading %v", first, heading.Bounds)
	}

	active.Advance(190 * time.Millisecond)
	moving := startupInk(active, brown)
	active.Advance(190 * time.Millisecond)
	joined := startupInk(active, brown)
	if moving.Dx() >= first.Dx() || joined.Dx() >= moving.Dx() || !startupCentered(joined, width, height) {
		t.Fatalf("carton halves should close at 380ms: %v, %v, %v", first, moving, joined)
	}
	active.Advance(25 * time.Millisecond)
	paused := append([]byte(nil), active.Image().Pix...)
	active.Advance(30 * time.Millisecond)
	if !bytes.Equal(active.Image().Pix, paused) || !startupInk(active, tape).Empty() {
		t.Fatal("the sealed carton should pause before the tape starts")
	}

	active.Advance(120 * time.Millisecond)
	partial := startupInk(active, tape)
	active.Advance(120 * time.Millisecond)
	moreTape := startupInk(active, tape)
	if partial.Empty() || moreTape.Max.Y <= partial.Max.Y {
		t.Fatalf("the tape should extend over 260ms: %v to %v", partial, moreTape)
	}

	active.Advance(25 * time.Millisecond)
	sealed := startupInk(active, brown)
	active.Advance(160 * time.Millisecond)
	mid := startupInk(active, brown)
	baseIcon := startupInk(base, brown)
	if mid.Dx() >= sealed.Dx() || startupDistance(mid, baseIcon) >= startupDistance(sealed, baseIcon) {
		t.Fatalf("sealed carton should shrink toward the header during docking: %v, %v, %v", sealed, mid, baseIcon)
	}
	active.Advance(180 * time.Millisecond)
	if active.FramePending() || !bytes.Equal(active.Image().Pix, base.Image().Pix) {
		t.Fatal("startup completion should restore the exact normal UI and stop")
	}
	active.Advance(time.Second)
	if active.FramePending() || !bytes.Equal(active.Image().Pix, base.Image().Pix) {
		t.Fatal("startup mark replayed after completion")
	}
}

func TestStartupMarkReducedMotionAndSwitch(t *testing.T) {
	const width, height = 550, 420
	still := ui.Preferences{ReduceMotion: true, TextScale: 1}
	base := ui.NewTesterWith((&application{}).view, width, height, ui.TesterOptions{Preferences: still})
	active := ui.NewTesterWith((&application{startupMark: &startupMark{}}).view, width, height, ui.TesterOptions{Preferences: still})
	if active.FramePending() || !bytes.Equal(active.Image().Pix, base.Image().Pix) {
		t.Fatal("reduced motion should enter the original UI immediately")
	}

	moving := ui.NewTester((&application{startupMark: &startupMark{}}).view, width, height)
	moving.Advance(190 * time.Millisecond)
	moving.SetPreferences(still)
	if moving.FramePending() || !bytes.Equal(moving.Image().Pix, base.Image().Pix) {
		t.Fatal("enabling reduced motion should finish the startup overlay immediately")
	}
	moving.SetPreferences(ui.Preferences{TextScale: 1})
	moving.Advance(time.Second)
	if moving.FramePending() || !bytes.Equal(moving.Image().Pix, base.Image().Pix) {
		t.Fatal("turning reduced motion off should not replay the startup mark")
	}
}

func TestStartupMarkAcceptsInputWhileAnimating(t *testing.T) {
	a := &application{startupMark: &startupMark{}}
	v := ui.NewTester(a.view, 550, 420)
	v.Advance(100 * time.Millisecond)
	if err := v.Click("设置"); err != nil || !a.settings.Open || !a.startupMark.done {
		t.Fatalf("input should open settings and finish startup: %v", err)
	}
}

func TestStartupMarkCentersAtWindowSizes(t *testing.T) {
	for _, size := range []struct{ width, height int }{{550, 420}, {720, 520}} {
		v := ui.NewTester((&application{startupMark: &startupMark{}}).view, size.width, size.height)
		if got := startupInk(v, ui.Hex("#9F6844")); got.Empty() || !startupCentered(got, size.width, size.height) {
			t.Fatalf("startup hero is not centered in %dx%d: %v", size.width, size.height, got)
		}
	}
}

func startupInk(v *ui.Tester, color ui.Color) image.Rectangle {
	var bounds image.Rectangle
	frame := v.Image()
	for y := frame.Rect.Min.Y; y < frame.Rect.Max.Y; y++ {
		for x := frame.Rect.Min.X; x < frame.Rect.Max.X; x++ {
			p := frame.RGBAAt(x, y)
			if p.R == color.R && p.G == color.G && p.B == color.B {
				bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return bounds
}

func startupCentered(bounds image.Rectangle, width, height int) bool {
	return startupAbs(bounds.Min.X+bounds.Max.X-width) <= 4 && startupAbs(bounds.Min.Y+bounds.Max.Y-height) <= 4
}

func startupDistance(a, b image.Rectangle) int {
	return startupAbs((a.Min.X+a.Max.X)-(b.Min.X+b.Max.X)) + startupAbs((a.Min.Y+a.Max.Y)-(b.Min.Y+b.Max.Y))
}

func startupOverlaps(bounds image.Rectangle, rect ui.Rect) bool {
	return bounds.Min.X < int(rect.X+rect.W) && bounds.Max.X > int(rect.X) &&
		bounds.Min.Y < int(rect.Y+rect.H) && bounds.Max.Y > int(rect.Y)
}

func startupAllColor(img *image.RGBA, rect ui.Rect, want ui.Color) bool {
	for y := int(rect.Y); y < int(rect.Y+rect.H); y++ {
		for x := int(rect.X); x < int(rect.X+rect.W); x++ {
			p := img.RGBAAt(x, y)
			if p.R != want.R || p.G != want.G || p.B != want.B {
				return false
			}
		}
	}
	return true
}

func startupAbs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
