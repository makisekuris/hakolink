package desktop

import (
	"time"

	"hakolink/internal/share"
)

const (
	receiveSampleInterval = 500 * time.Millisecond
	receiveRateWindow     = 3 * time.Second
)

type receiveByteSample struct {
	at    time.Time
	bytes int64
}

type receiveRates struct {
	server *share.Server
	next   time.Time
	files  map[uint64][]receiveByteSample
}

// File IDs belong to one server. Sample all active uploads together, even
// when the owner is looking at the Share tab or another session.
func (r *receiveRates) sample(server *share.Server, sessions []share.ReceiveSession, now time.Time) {
	if r.server != server {
		*r = receiveRates{server: server}
	}
	if now.Before(r.next) {
		return
	}
	var active map[uint64][]receiveByteSample
	for _, session := range sessions {
		for _, file := range session.Files {
			if file.Status != share.ReceiveActive {
				continue
			}
			if active == nil {
				active = make(map[uint64][]receiveByteSample)
			}
			samples := r.files[file.ID]
			for len(samples) > 0 && now.Sub(samples[0].at) > receiveRateWindow {
				samples = samples[1:]
			}
			active[file.ID] = append(samples, receiveByteSample{at: now, bytes: file.Bytes})
		}
	}
	r.files = active
	r.next = time.Time{}
	if len(active) > 0 {
		r.next = now.Add(receiveSampleInterval)
	}
}

func (r *receiveRates) value(id uint64) (float64, bool) {
	samples := r.files[id]
	if len(samples) < 2 {
		return 0, false
	}
	first, last := samples[0], samples[len(samples)-1]
	return float64(last.bytes-first.bytes) / last.at.Sub(first.at).Seconds(), true
}
