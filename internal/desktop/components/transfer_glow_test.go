package components

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestTransferGlowPaintsWithoutRebuilding(t *testing.T) {
	builds := 0
	v := ui.NewTesterWith(func(c *ui.Context) {
		builds++
		ui.Column(c).Fill().Padding(20).Children(func() {
			TransferCard(c, true, func() {
				ui.Text(c, "接收会话 1")
			}, func() {}, nil)
		})
	}, 360, 120, ui.TesterOptions{Now: time.Unix(100, 0)})
	if !v.FramePending() {
		t.Fatal("active transfer card did not request an animation frame")
	}
	count, first := builds, bytes.Clone(v.Image().Pix)
	v.Advance(500 * time.Millisecond)
	if builds != count {
		t.Fatalf("glow rebuilt the card: builds %d → %d", count, builds)
	}
	if bytes.Equal(first, v.Image().Pix) {
		t.Fatal("glow did not move during its paint-only animation")
	}

	v.SetPreferences(ui.Preferences{ReduceMotion: true, TextScale: 1})
	if v.FramePending() {
		t.Fatal("reduced motion kept the receive glow animating")
	}
	static := bytes.Clone(v.Image().Pix)
	v.Advance(500 * time.Millisecond)
	v.Frame()
	if !bytes.Equal(static, v.Image().Pix) {
		t.Fatal("reduced-motion glow changed its fixed angle")
	}
}

func TestTransferGlowCompletesAClockwiseTenSecondTurn(t *testing.T) {
	start := time.Unix(100, 0)
	if got := transferGlowAngle(start.Add(transferGlowPeriod)); got != transferGlowAngle(start) {
		t.Fatalf("one turn changed the angle: start %v, after %v", transferGlowAngle(start), got)
	}
	if got := transferGlowAngle(start.Add(2500 * time.Millisecond)); got != 90 {
		t.Fatalf("quarter turn angle = %v, want 90", got)
	}
}
