package transferfmt

import "time"

// LocalDateTime displays a timestamp in local time or marks a missing record.
func LocalDateTime(t time.Time) string {
	if t.IsZero() {
		return "未记录"
	}
	return t.Local().Format(time.DateTime)
}
