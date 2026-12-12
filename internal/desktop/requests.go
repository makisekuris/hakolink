package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

func fileRequestStatus(c *ui.Context, file share.Share) {
	t := c.Theme()
	status := ""
	color := t.TextMuted
	switch {
	case len(file.Active) > 0:
		status, color = "请求中", t.Accent
	case file.HasRequests:
		status = "已请求"
	default:
		return
	}
	ui.Text(c, status).Role(ui.RoleStatus).TextColor(color).FontWeight(600).Shrink(0)
}

func fileRestrictionTags(c *ui.Context, file share.Share) {
	limits := file.Limits
	if limits.MaxRequests > 0 {
		remaining := limits.MaxRequests - file.UsedRequests
		fileRestrictionTag(c, fmt.Sprintf("剩余%d/%d", remaining, limits.MaxRequests),
			fmt.Sprintf("下载次数上限 %d 次，剩余 %d 次", limits.MaxRequests, remaining))
	}
	if limits.LifetimeHours > 0 {
		label := fmt.Sprintf("%dh", limits.LifetimeHours)
		fileRestrictionTag(c, label, fmt.Sprintf("有效期 %d 小时", limits.LifetimeHours))
	}
}

func fileRestrictionTag(c *ui.Context, label, hint string) {
	t := c.Theme()
	ui.Text(c, label).SingleLine().TruncateMiddle().FontSize(12).FontWeight(600).
		TextColor(t.Text).Padding(1, 6).Radius(5).Tooltip(hint).
		Background(t.SurfacePressed).Border(1, t.Border).Shrink(1).MinWidth(0)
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
