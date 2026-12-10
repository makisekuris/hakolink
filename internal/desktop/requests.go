package desktop

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"

	"lanshare/internal/history"
	"lanshare/internal/share"
	"lanshare/internal/transferfmt"
)

func fileRequests(c *ui.Context, file share.Share, downloads []history.Download) {
	t := c.Theme()
	active := file.Active
	if len(active) > 0 && len(downloads) > 0 {
		active = nil
		for _, row := range connectionsFor(file, downloads) {
			active = append(active, row.active...)
		}
	}
	if len(active) > 0 {
		ui.Column(c).Padding(9, 12).Gap(8).Radius(8).Background(t.SurfaceHover).Children(func() {
			ui.Textf(c, "传输中（%d）", len(active)).FontSize(14).FontWeight(600)
			for _, tr := range active {
				transferRow(c, tr)
			}
		})
	}
	if len(downloads) == 0 {
		return
	}

	var attempts []history.Attempt
	for _, download := range downloads {
		attempts = append(attempts, download.Attempts...)
	}
	slices.SortStableFunc(attempts, func(a, b history.Attempt) int { return b.EndedAt.Compare(a.EndedAt) })
	ui.Column(c).Padding(9, 12).Gap(5).Radius(8).Background(t.SurfaceHover).FontSize(14).Children(func() {
		ui.Text(c, "请求记录").FontWeight(600).Role(ui.RoleHeading)
		for _, attempt := range attempts {
			ui.Row(c).Gap(10).Children(func() {
				ui.Text(c, requestStatus(attempt.Status)).Grow(1)
				ui.Textf(c, "%s / %s", byteSize(attempt.BytesSent), byteSize(attempt.TotalBytes)).
					FontFeatures("tnum").Tooltip(fmt.Sprintf("已发送 %d 字节，共 %d 字节。", attempt.BytesSent, attempt.TotalBytes))
			})
		}
	})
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

func transferRow(c *ui.Context, tr share.Transfer) {
	t := c.Theme()
	fraction, percent := transferfmt.Progress(tr.BytesSent, tr.TotalBytes)
	detail := fmt.Sprintf("已发送 %d 字节，共 %d 字节。", tr.BytesSent, tr.TotalBytes)
	ui.Column(c).Gap(4).Children(func() {
		ui.Row(c).Gap(10).Children(func() {
			ui.Text(c, tr.IP).FontSize(14).Font("monospace").Selectable().Shrink(0)
			ui.Textf(c, "%s / %s (%d%%)", byteSize(tr.BytesSent), byteSize(tr.TotalBytes), percent).
				Grow(1).SingleLine().FontSize(14).FontFeatures("tnum").Tooltip(detail)
			ui.Text(c, tr.StartedAt.Local().Format("15:04:05 开始")).FontSize(14).TextColor(t.TextMuted).Shrink(0)
		})
		ui.Progress(c, fraction).Label(tr.IP + " 的下载进度").Description(detail)
	})
}
