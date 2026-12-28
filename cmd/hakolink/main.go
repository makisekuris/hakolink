package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/charmbracelet/x/term"

	"hakolink/internal/buildinfo"
	"hakolink/internal/headless"
	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func usage(w io.Writer) {
	fmt.Fprintf(w, `通过局域网共享文件或接收上传。默认在交互终端运行。

用法
  hakolink share [选项] 文件或文件夹...
  hakolink [receive] [选项]
  hakolink --version

通用选项
  --port PORT  首选 HTTP 端口，默认为 %d。指定 0 或首选端口被占用时使用空闲端口。
  --bind IP    只监听指定的局域网或回环 IPv4 地址。可重复指定。
  --strict-port  指定的非零端口被占用时直接报错。
  --qr         启动时显示二维码。交互模式按 v 切换显示。
  -h, --help   显示帮助。
  --version    显示 HakoLink 版本。

非交互模式
  --headless   前台运行，不读取键盘。标准输出只写链接，日志和二维码写入标准错误。
  --json       自动启用 --headless，标准输出改为逐行 JSON 事件。
  --progress   每 500 ms 输出活动传输的进度。
  --idle-timeout DURATION  连续空闲指定时长后退出，如 10m。
  有效期结束或所有文件的次数用尽后，等待已接受的传输完成再退出。

共享文件
  单个文件生成直链。多个路径或文件夹生成一个分组链接。
  递归扫描一次，跳过隐藏项、符号链接和特殊文件。用 -- 分隔以 - 开头的路径。
  --lifetime DURATION  有效期为整小时（如 2h），默认 never，退出前不失效。
  --max-downloads N    每个文件的下载上限，默认不限。1 表示完整发送一次，
                       2 及以上按请求计数，包含分段请求和中断的传输。
  --once               每个文件完整发送一次后自动退出。

接收文件
  --once       非交互模式下成功保存一个文件后退出，失败可重试。
  --dir DIR    接收目录，默认为系统下载目录。支持相对路径，目录不存在时会创建。
  --lifetime   有效期（如 30m 或 2h），默认 10m。never 表示不自动失效。
               %s
  --max-mib    单文件上限，单位 MiB（例如 512）。默认 auto，取 10 GiB 与目标盘可用空间中的较小值。
  --key KEY    首个链接的接收码，由 4 位英文字母或数字组成，区分大小写。留空或省略时随机生成。
`, share.DefaultPort, share.ReceiveNoExpiryNotice)
}

func run(args []string, stdin, stdout *os.File, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "--version" {
		fmt.Fprintln(stdout, buildinfo.Version())
		return 0
	}
	opts, err := parseOptions(args)
	if errors.Is(err, flag.ErrHelp) {
		usage(stdout)
		return 0
	}
	output := headless.Output{Stdout: stdout, Stderr: stderr, JSON: opts.json, QR: opts.qr}
	if err != nil {
		if opts.json {
			if writeErr := output.Write(headless.Event{Event: "error", Error: err.Error()}); writeErr != nil {
				fmt.Fprintln(stderr, writeErr)
			}
			return 2
		}
		fmt.Fprintln(stderr, transferfmt.TerminalText(err.Error()))
		usage(stderr)
		return 2
	}
	if !opts.headless && (!term.IsTerminal(stdin.Fd()) || !term.IsTerminal(stdout.Fd())) {
		fmt.Fprintln(stderr, "默认模式需要交互终端。请使用 --headless 或 --json，或通过 SSH -t 分配终端。")
		usage(stderr)
		return 1
	}
	exit, err := runService(opts, stdin, stdout, output)
	if err != nil {
		if writeErr := output.Write(headless.Event{Event: "error", Error: err.Error()}); writeErr != nil {
			fmt.Fprintln(stderr, writeErr)
		}
		return 1
	}
	if opts.headless {
		if err := output.Write(headless.Event{Event: "stopped", Reason: exit.Reason}); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	return exit.Code
}
