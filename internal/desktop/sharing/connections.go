package sharing

import (
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/locales"
	"hakolink/internal/history"
	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

type connection struct {
	download history.Download
	active   []share.Transfer
	latest   time.Time
}

// A live resume belongs to its existing download before its final request
// has produced a history entry. A fresh request gets a separate row.
func connectionsFor(file share.Share, downloads []history.Download) []connection {
	rows := make([]connection, 0, len(downloads)+len(file.Active))
	byID := make(map[string]int, len(downloads))
	for _, download := range downloads {
		last := download.Attempts[len(download.Attempts)-1]
		byID[download.ID] = len(rows)
		rows = append(rows, connection{download: download, latest: last.EndedAt})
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
			rows = append(rows, connection{download: history.Download{ID: tr.DownloadID, File: file.File}})
		}
		row := &rows[i]
		row.active = append(row.active, tr)
		if tr.StartedAt.After(row.latest) {
			row.latest = tr.StartedAt
		}
	}
	slices.SortStableFunc(rows, func(a, b connection) int { return b.latest.Compare(a.latest) })
	return rows
}

func (p *Panel) connections(c *ui.Context, file share.Share, downloads []history.Download) {
	rows := connectionsFor(file, downloads)
	if len(rows) == 0 {
		ui.Text(c, locales.ShareNoConnectionRecords()).TextColor(c.Theme().TextMuted).PaddingY(2).
			MarginStart(c.Theme().Space(drawerTextSpacing))
		return
	}
	p.drawer.list.Key = func(i int) any {
		row := rows[i]
		if row.download.ID != "" {
			return row.download.ID
		}
		tr := row.active[0]
		return struct {
			ip    string
			start time.Time
		}{tr.IP, tr.StartedAt}
	}
	ui.List(c.Key("connections"), &p.drawer.list, len(rows), func(i int) {
		connectionCard(c, rows[i])
	}).Grow(1).Gap(9).Label(locales.ShareDownloadConnectionRecords())
}

func connectionCard(c *ui.Context, row connection) {
	t := c.Theme()
	d := row.download
	var ip, status string
	var start, end time.Time
	var offset int64
	statusColor := t.Accent
	covered := d.CoveredBytes
	if len(d.Attempts) > 0 {
		first, last := d.Attempts[0], d.Attempts[len(d.Attempts)-1]
		ip, start, offset, end = first.IP, first.StartedAt, first.Offset, last.EndedAt
		status = requestStatus(last.Status)
		switch last.Status {
		case history.Interrupted, history.SourceModified:
			statusColor = t.Danger
		case history.Stopped:
			statusColor = t.TextMuted
		}
		if last.Status == history.Completed && first.Offset >= 0 {
			if first.Offset == 0 && covered >= uint64(d.File.Size) {
				status = locales.ShareCompleteFile()
			} else {
				status = locales.ShareSegmentComplete()
			}
		}
	} else {
		tr := row.active[0]
		ip, start, offset = tr.IP, tr.StartedAt, tr.Offset
	}
	if len(row.active) > 0 {
		end = time.Time{}
		statusColor = t.Accent
		status = locales.ShareDownloading()
		if len(d.Attempts) > 0 {
			status = locales.ShareResuming()
		}
		for _, tr := range row.active {
			covered = max(covered, d.CoveredWith(tr.Offset, tr.BytesSent))
		}
	}
	drawerCard(c, 13).Gap(7).Children(func() {
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, ip).Grow(1).MinWidth(0).Font("monospace").FontWeight(600).Selectable()
			ui.Text(c, status).FontSize(12).FontWeight(600).TextColor(statusColor).Shrink(0)
		})
		if offset < 0 {
			ui.Text(c, locales.ShareResponseSent(transferfmt.ByteSize(covered))).FontFeatures("tnum")
		} else {
			ui.Text(c, locales.ShareTransferred(transferfmt.ByteSize(covered), transferfmt.ByteSize(uint64(d.File.Size)))).
				FontFeatures("tnum").Tooltip(locales.ShareTransferredTooltip(strconv.FormatUint(covered, 10), strconv.FormatInt(d.File.Size, 10)))
		}
		ui.Text(c, timeRange(start, end)).FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted)
	})
}

func timeRange(start, end time.Time) string {
	if end.IsZero() {
		return locales.ShareStarted(locales.LocalDateTime(start))
	}
	if start.Local().Format(time.DateOnly) == end.Local().Format(time.DateOnly) {
		return locales.ShareTimeRange(locales.LocalDateTime(start), locales.LocalTime(end))
	}
	return locales.ShareTimeRange(locales.LocalDateTime(start), locales.LocalDateTime(end))
}
