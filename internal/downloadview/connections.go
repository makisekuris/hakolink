package downloadview

import (
	"slices"
	"time"

	"hakolink/internal/history"
	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

type Connection struct {
	download history.Download
	active   []share.Transfer
	latest   time.Time
}

func (row Connection) Key() any {
	if row.download.ID != "" {
		return row.download.ID
	}
	tr := row.active[0]
	return struct {
		ip    string
		start time.Time
	}{tr.IP, tr.StartedAt}
}

// A live resume belongs to its existing download before its final request
// has produced a history entry. A fresh request gets a separate row.
func Connections(file share.Share, downloads []history.Download) []Connection {
	rows := make([]Connection, 0, len(downloads)+len(file.Active))
	byID := make(map[string]int, len(downloads))
	for _, download := range downloads {
		last := download.Attempts[len(download.Attempts)-1]
		byID[download.ID] = len(rows)
		rows = append(rows, Connection{download: download, latest: last.EndedAt})
	}
	for _, tr := range file.Active {
		i, exists := byID[tr.DownloadID]
		if exists && tr.DownloadID != "" {
			// Downloads is read after the live snapshot. This request may
			// already have moved from the server into the terminal history.
			attempts := rows[i].download.Attempts
			if slices.ContainsFunc(attempts, func(attempt history.Attempt) bool {
				return attempt.StartedAt.Equal(tr.StartedAt)
			}) {
				continue
			}
		} else {
			i = len(rows)
			byID[tr.DownloadID] = i
			rows = append(rows, Connection{download: history.Download{ID: tr.DownloadID, File: file.File}})
		}
		row := &rows[i]
		row.active = append(row.active, tr)
		if tr.StartedAt.After(row.latest) {
			row.latest = tr.StartedAt
		}
	}
	slices.SortStableFunc(rows, func(a, b Connection) int { return b.latest.Compare(a.latest) })
	return rows
}

// Details describes one download, counting overlapping retries only once.
// An empty Result means the download still has an active connection.
type Details struct {
	IP, Label     string
	Start, End    time.Time
	Offset        int64
	Covered, Size uint64
	Result        history.Status
}

func (row Connection) Details() Details {
	d := row.download
	var ip, status string
	var start, end time.Time
	var offset int64
	var result history.Status
	covered := d.CoveredBytes
	if len(d.Attempts) > 0 {
		first, last := d.Attempts[0], d.Attempts[len(d.Attempts)-1]
		ip, start, offset, end = first.IP, first.StartedAt, first.Offset, last.EndedAt
		status = requestStatus(last.Status)
		result = last.Status
		if last.Status == history.Completed && first.Offset >= 0 {
			if first.Offset == 0 && covered >= uint64(d.File.Size) {
				status = "已发送完整文件"
			} else {
				status = "分段已完成"
			}
		}
	} else {
		tr := row.active[0]
		ip, start, offset = tr.IP, tr.StartedAt, tr.Offset
	}
	if len(row.active) > 0 {
		end = time.Time{}
		result = ""
		status = "下载中"
		if len(d.Attempts) > 0 {
			status = "续传中"
		}
		for _, tr := range row.active {
			covered = max(covered, d.CoveredWith(tr.Offset, tr.BytesSent))
		}
	}

	return Details{
		IP: ip, Label: status, Start: start, End: end, Offset: offset,
		Covered: covered, Size: uint64(d.File.Size), Result: result,
	}
}

func requestStatus(status history.Status) string {
	switch status {
	case history.Completed:
		return "已完成"
	case history.Interrupted:
		return "已中断"
	case history.Stopped:
		return "服务已停止"
	case history.SourceModified:
		return "源文件已修改"
	}
	return string(status)
}

func (d Details) TimeRange() string {
	start, end := d.Start, d.End
	if end.IsZero() {
		return transferfmt.LocalDateTime(start) + " 开始"
	}
	if start.Local().Format(time.DateOnly) == end.Local().Format(time.DateOnly) {
		return transferfmt.LocalDateTime(start) + " — " + end.Local().Format(time.TimeOnly)
	}
	return transferfmt.LocalDateTime(start) + " — " + transferfmt.LocalDateTime(end)
}
