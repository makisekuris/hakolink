package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/adrg/xdg"
	"github.com/charmbracelet/x/term"

	"lanshare/internal/buildinfo"
	"lanshare/internal/share"
	"lanshare/internal/tui"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func usage(w io.Writer) {
	fmt.Fprintf(w, `在交互终端开启局域网接收链接，查看文件上传进度。

用法
  hakolink [receive] [--dir DIR] [--port PORT] [--lifetime DURATION|never] [--max-mib MIB|auto] [--key KEY]
  hakolink --version

  --dir DIR    接收目录，默认为系统下载目录。支持相对路径，目录不存在时会创建。
  --port PORT  首选 HTTP 端口，默认为 %d。指定 0 或首选端口被占用时使用空闲端口。
  --lifetime   有效期（如 30m 或 2h），默认 10m。never 表示不自动失效。
               %s
  --max-mib    单文件上限，单位 MiB（例如 512）。默认 auto，取 10 GiB 与目标盘可用空间中的较小值。
  --key KEY    首个链接的接收码，由 4 位英文字母或数字组成，区分大小写。留空或省略时随机生成。
  --version    显示 HakoLink 版本。
  -h, --help   显示帮助。
`, share.DefaultPort, share.ReceiveNoExpiryNotice)
}

type receiveOptions struct {
	directory string
	port      uint16
	settings  tui.LinkSettings
}

func parseOptions(args []string) (receiveOptions, error) {
	if len(args) > 0 && args[0] == "receive" {
		args = args[1:]
	}
	flags := flag.NewFlagSet("hakolink receive", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	directory := flags.String("dir", xdg.UserDirs.Download, "")
	portText := flags.String("port", strconv.Itoa(int(share.DefaultPort)), "")
	lifetime := flags.String("lifetime", share.ReceiveLinkLifetime.String(), "")
	maxMiB := flags.String("max-mib", tui.AutoMaxMiB, "")
	key := flags.String("key", "", "")
	if err := flags.Parse(args); err != nil {
		return receiveOptions{}, err
	}
	if flags.NArg() > 0 {
		return receiveOptions{}, fmt.Errorf("无法识别参数 %q", flags.Arg(0))
	}
	if *directory == "" {
		return receiveOptions{}, errors.New("请用 --dir 指定接收目录")
	}
	port, err := strconv.ParseUint(*portText, 10, 16)
	if err != nil {
		return receiveOptions{}, fmt.Errorf("--port 需要 0 到 65535 之间的十进制整数，收到 %q", *portText)
	}
	settings, err := tui.ParseLinkSettings(*lifetime, *maxMiB, *key)
	if err != nil {
		return receiveOptions{}, err
	}
	return receiveOptions{directory: *directory, port: uint16(port), settings: settings}, nil
}

func run(args []string, stdin, stdout *os.File, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "--version" {
		fmt.Fprintln(stdout, buildinfo.Version())
		return 0
	}
	options, err := parseOptions(args)
	if errors.Is(err, flag.ErrHelp) {
		usage(stdout)
		return 0
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		usage(stderr)
		return 2
	}
	if !term.IsTerminal(stdin.Fd()) || !term.IsTerminal(stdout.Fd()) {
		fmt.Fprintln(stderr, "接收文件需要交互终端。请在终端直接运行，使用 SSH 时可加 -t 分配终端。")
		usage(stderr)
		return 1
	}
	if err := receive(options, stdin, stdout); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
