package receive

import "hakolink/internal/share"

// ActiveCount reports the number of uploads whose request bodies are still
// being received.
func ActiveCount(files []share.ReceivedFile) int {
	active := 0
	for _, file := range files {
		if file.Status == share.ReceiveActive {
			active++
		}
	}
	return active
}
