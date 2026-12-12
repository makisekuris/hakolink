package desktop

import (
	"testing"
	"time"

	"hakolink/internal/share"
)

func TestReceiveRateRecentBytes(t *testing.T) {
	server := &share.Server{}
	sessions := []share.ReceiveSession{{Files: []share.ReceivedFile{{ID: 1, Status: share.ReceiveActive}}}}
	rates := receiveRates{}
	start := time.Unix(100, 0)
	step := func(after time.Duration, bytes int64, want float64, available bool) {
		t.Helper()
		sessions[0].Files[0].Bytes = bytes
		rates.sample(server, sessions, start.Add(after))
		if got, ok := rates.value(1); got != want || ok != available {
			t.Fatalf("after %s: got (%g, %t), want (%g, %t)", after, got, ok, want, available)
		}
	}
	step(0, 1000, 0, false)
	step(time.Millisecond, 1000, 0, false)
	step(time.Second, 3000, 2000, true)
	step(2*time.Second, 3000, 1000, true)
	step(4*time.Second, 3000, 0, true)
	step(10*time.Second, 6000, 0, false)
	server = &share.Server{}
	step(10*time.Second, 10, 0, false)
	sessions[0].Files[0].Status = share.ReceiveSaved
	step(11*time.Second, 10, 0, false)
	if !rates.next.IsZero() {
		t.Fatal("continued sampling a completed transfer")
	}
}
