package desktop

import (
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

type drawerState struct {
	path string
	open bool
	tab  int
	list ui.ListState
}

// MyGo Tabs uses three theme spacing units on either side of each label.
const drawerTextSpacing = 3

func drawerCard(c *ui.Context, verticalPadding float32) ui.Element {
	t := c.Theme()
	const border = 1
	return ui.Column(c).Padding(verticalPadding, t.Space(drawerTextSpacing)-border).
		Radius(10).Background(t.Surface).Border(border, t.Border)
}

func (a *application) fileDrawer(c *ui.Context, files []share.Share) {
	width, _ := c.Size()
	mobile.Drawer(c, &a.drawer.open, mobile.DrawerOptions{End: true, Width: min(500, width*.86)}, func() {
		i := slices.IndexFunc(files, func(f share.Share) bool { return f.Path == a.drawer.path })
		if i < 0 {
			a.drawer.open = false
			return
		}
		file := files[i]
		body := ui.Column(c.Key(file.Path)).Fill().Padding(20).Gap(14)
		// MyGo 0.11.1 sets the slide target after laying out its draggable
		// panel. Request the frame that applies that target on an idle window.
		bounds := body.Bounds()
		if bounds.W > 0 && ((a.drawer.open && bounds.X >= width-.5) || (!a.drawer.open && bounds.X < width-.5)) {
			c.AnimationFrame()
		}
		body.Children(func() {
			ui.Row(c).MarginStart(c.Theme().Space(drawerTextSpacing)).Gap(12).Children(func() {
				ui.Text(c, file.Name).Grow(1).SingleLine().Tooltip(file.Name).
					Role(ui.RoleHeading).FontSize(20).FontWeight(650)
				desktopButton(c, "关闭", buttonOutline, false).Label("关闭文件详情").AutoFocus().
					OnClick(func() { a.drawer.open = false })
			})
			ui.Tabs(c, &a.drawer.tab, "连接记录", "详细信息").Label("文件详情标签页")
			if a.drawer.tab == 0 {
				var downloads []history.Download
				if a.history != nil {
					downloads = a.history.Downloads(file.Path)
				}
				a.connections(c, file, downloads)
			} else {
				a.fileInformation(c, file)
			}
		})
	})
}

func sharingState(file share.Share) string {
	switch {
	case file.Revoked:
		return "已撤销"
	case file.ID == "":
		return "未共享"
	case !published(file):
		return "已暂停"
	default:
		return "共享中"
	}
}

func (a *application) fileInformation(c *ui.Context, file share.Share) {
	t := c.Theme()
	created := "系统未提供创建时间"
	if !file.CreatedAt.IsZero() {
		created = localDateTime(file.CreatedAt)
	}
	fields := [...]struct {
		label, value string
		copyable     bool
	}{
		{"文件名", file.Name, true},
		{"路径", file.Path, true},
		{"文件大小", fmt.Sprintf("%s（%d 字节）", byteSize(uint64(file.Size)), file.Size), false},
		{"创建时间", created, false},
		{"修改时间", localDateTime(file.ModifiedAt), false},
		{"最近共享时间", localDateTime(file.SharedAt), false},
		{"共享状态", sharingState(file), false},
	}
	ui.Scroll(c.Key("metadata")).Grow(1).Label("文件属性").Children(func() {
		drawerCard(c, 15).Gap(13).Children(func() {
			for _, field := range fields {
				ui.Column(c).Gap(3).Children(func() {
					ui.Text(c, field.label).FontSize(12).TextColor(t.TextMuted)
					if !field.copyable {
						ui.Text(c, field.value).Selectable()
						return
					}
					action := "复制" + field.label
					button := ui.ButtonBase(c).Column().AlignSelf(ui.Start).AlignItems(ui.Stretch).MaxWidthPercent(100).
						Label(action).Description(field.value).Tooltip(action).Cursor(ui.CursorPointer)
					button.Children(func() {
						text := ui.Text(c, field.value)
						if button.Hovered() {
							text.Underline()
						}
					})
					button.OnClick(func() { a.copyText(c, field.label, field.value) })
				})
			}
		})
	})
}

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

func (a *application) connections(c *ui.Context, file share.Share, downloads []history.Download) {
	rows := connectionsFor(file, downloads)
	if len(rows) == 0 {
		ui.Text(c, "暂无连接记录").TextColor(c.Theme().TextMuted).PaddingY(2).
			MarginStart(c.Theme().Space(drawerTextSpacing))
		return
	}
	a.drawer.list.Key = func(i int) any {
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
	ui.List(c.Key("connections"), &a.drawer.list, len(rows), func(i int) {
		connectionCard(c, rows[i])
	}).Grow(1).Gap(9).Label("下载连接记录")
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
		statusColor = t.Accent
		status = "下载中"
		if len(d.Attempts) > 0 {
			status = "续传中"
		}
		for _, tr := range row.active {
			covered = max(covered, d.CoveredWith(tr.Offset, tr.BytesSent))
		}
	}
	drawerCard(c, 13).Gap(7).Children(func() {
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, ip).Grow(1).Font("monospace").FontWeight(600).Selectable()
			ui.Text(c, status).FontSize(12).FontWeight(600).TextColor(statusColor)
		})
		if offset < 0 {
			ui.Textf(c, "响应已发送 %s", byteSize(covered)).FontFeatures("tnum")
		} else {
			ui.Textf(c, "已传 %s / 文件 %s", byteSize(covered), byteSize(uint64(d.File.Size))).
				FontFeatures("tnum").Tooltip(fmt.Sprintf("已传文件内容 %d 字节，文件总计 %d 字节。", covered, d.File.Size))
		}
		ui.Text(c, timeRange(start, end)).FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted)
	})
}

func localDateTime(t time.Time) string {
	if t.IsZero() {
		return "未记录"
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

func timeRange(start, end time.Time) string {
	if end.IsZero() {
		return localDateTime(start) + " 开始"
	}
	if start.Local().Format(time.DateOnly) == end.Local().Format(time.DateOnly) {
		return localDateTime(start) + " — " + end.Local().Format(time.TimeOnly)
	}
	return localDateTime(start) + " — " + localDateTime(end)
}
