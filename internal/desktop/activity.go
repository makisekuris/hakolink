package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/share"
)

type activityLevel uint8

const (
	activityIdle activityLevel = iota
	activityReady
	activityTransferring
)

type transferTabState struct {
	name, status, description string
	level                     activityLevel
}

func hasShareLink(file share.Share) bool {
	return file.ID != "" && !file.Revoked
}

func published(file share.Share) bool {
	return hasShareLink(file) && (file.Source.Kind == share.SourceOK || file.Source.Kind == share.SourceUnchecked)
}

type receiveProgress struct {
	active       int
	bytes, total uint64
	unknownTotal bool
}

func activeReceiveProgress(files []share.ReceivedFile) receiveProgress {
	var progress receiveProgress
	for _, file := range files {
		if file.Status != share.ReceiveActive {
			continue
		}
		progress.active++
		progress.bytes += uint64(file.Bytes)
		if file.Total < 0 {
			progress.unknownTotal = true
		} else {
			progress.total += uint64(file.Total)
		}
	}
	return progress
}

func transferTabStates(files []share.Share, inbox []share.ReceiveSession) [2]transferTabState {
	shared, downloads := 0, 0
	for _, f := range files {
		if published(f) {
			shared++
		}
		downloads += len(f.Active)
	}
	open, uploads := 0, 0
	for _, session := range inbox {
		if session.Status == share.ReceiveOpen {
			open++
		}
		uploads += activeReceiveProgress(session.Files).active
	}

	out := transferTabState{name: "共享文件", status: "暂无共享"}
	switch {
	case downloads > 0:
		out.level = activityTransferring
		out.status = fmt.Sprintf("可下载 %d · %d 个下载连接", shared, downloads)
		out.description = fmt.Sprintf("%d 个文件可下载，%d 个连接正在下载", shared, downloads)
	case shared > 0:
		out.level = activityReady
		out.status = fmt.Sprintf("%d 个文件可下载", shared)
	}
	in := transferTabState{name: "接收文件", status: "链接未开启"}
	switch {
	case uploads > 0:
		in.level = activityTransferring
		in.status = fmt.Sprintf("正在接收 %d 个文件", uploads)
		in.description = fmt.Sprintf("%d 个链接开放，正在接收 %d 个文件", open, uploads)
	case open > 0:
		in.level = activityReady
		in.status = fmt.Sprintf("%d 个链接等待上传", open)
	}
	return [2]transferTabState{out, in}
}

// The highlight is paint-only. A moving line never rebuilds the queue or
// reads its download history, and an off-screen row requests no frames.
func activityLine(c *ui.Context, element ui.Element) {
	t := c.Theme()
	still := c.Preferences().ReduceMotion
	track := t.Border.Mix(t.Accent, .27)
	shine := ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: track, At: 0}, {Color: t.Accent, At: .65}, {Color: track, At: 1},
	}}
	element.DrawOver(func(p *ui.Painter, r ui.Rect) {
		line := ui.Rect{X: r.X + 10, Y: r.Y + 1, W: r.W - 20, H: 2}
		if line.W <= 0 {
			return
		}
		if still {
			p.Fill(line, t.Accent, 1)
			return
		}
		p.Fill(line, track, 1)
		band := line
		band.W = min(line.W*.45, 180)
		phase := float32(p.Now().UnixMilli()%2100) / 2100
		band.X += (line.W+band.W)*phase - band.W
		p.Clip(line, 1, func() { p.FillGradient(band, shine, 1) })
		p.AnimationFrameRate(30)
	})
}
