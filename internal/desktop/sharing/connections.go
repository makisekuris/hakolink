package sharing

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/downloadview"
	"hakolink/internal/history"
	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

func (p *Panel) connections(c *ui.Context, file share.Share, downloads []history.Download) {
	rows := downloadview.Connections(file, downloads)
	if len(rows) == 0 {
		ui.Text(c, "暂无连接记录").TextColor(c.Theme().TextMuted).PaddingY(2).
			MarginStart(c.Theme().Space(drawerTextSpacing))
		return
	}
	p.drawer.list.Key = func(i int) any {
		return rows[i].Key()
	}
	ui.List(c.Key("connections"), &p.drawer.list, len(rows), func(i int) {
		connectionCard(c, rows[i].Details())
	}).Grow(1).Gap(9).Label("下载连接记录")
}

func connectionCard(c *ui.Context, d downloadview.Details) {
	t := c.Theme()
	statusColor := t.Accent
	switch d.Result {
	case history.Interrupted, history.SourceModified:
		statusColor = t.Danger
	case history.Stopped:
		statusColor = t.TextMuted
	}
	drawerCard(c, 13).Gap(7).Children(func() {
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, d.IP).Grow(1).Font("monospace").FontWeight(600).Selectable()
			ui.Text(c, d.Label).FontSize(12).FontWeight(600).TextColor(statusColor)
		})
		if d.Offset < 0 {
			ui.Textf(c, "响应已发送 %s", transferfmt.ByteSize(d.Covered)).FontFeatures("tnum")
		} else {
			ui.Textf(c, "已传 %s / 文件 %s", transferfmt.ByteSize(d.Covered), transferfmt.ByteSize(d.Size)).
				FontFeatures("tnum").Tooltip(fmt.Sprintf("已传文件内容 %d 字节，文件总计 %d 字节。", d.Covered, d.Size))
		}
		ui.Text(c, d.TimeRange()).FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted)
	})
}
