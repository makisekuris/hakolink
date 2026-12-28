package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"slices"
	"strconv"
	"time"

	"github.com/adrg/xdg"

	"hakolink/internal/cli"
	"hakolink/internal/history"
	"hakolink/internal/lan"
	"hakolink/internal/share"
)

type options struct {
	port                     uint16
	qr                       bool
	headless, json, progress bool
	idleTimeout              time.Duration
	bind                     []lan.Address
	strictPort               bool

	// A nonempty path list selects sharing instead of the default receiver.
	paths  []string
	limits history.ShareLimits
	once   bool

	directory string
	settings  cli.LinkSettings
}

func parseOptions(args []string) (options, error) {
	var opts options
	command := "receive"
	if len(args) > 0 && (args[0] == "receive" || args[0] == "share") {
		command, args = args[0], args[1:]
	}
	flags := flag.NewFlagSet("hakolink "+command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolVar(&opts.qr, "qr", false, "")
	flags.BoolVar(&opts.headless, "headless", false, "")
	flags.BoolVar(&opts.json, "json", false, "")
	flags.BoolVar(&opts.progress, "progress", false, "")
	flags.BoolVar(&opts.once, "once", false, "")
	flags.BoolVar(&opts.strictPort, "strict-port", false, "")
	flags.Func("idle-timeout", "", func(value string) error {
		d, err := time.ParseDuration(value)
		if err != nil || d <= 0 {
			return fmt.Errorf("空闲超时需要正时长，收到 %q", value)
		}
		opts.idleTimeout = d
		return nil
	})
	flags.Func("bind", "", func(value string) error {
		ip, err := netip.ParseAddr(value)
		if err != nil || !lan.CanListen(ip) {
			return fmt.Errorf("需要局域网或回环 IPv4 地址，收到 %q", value)
		}
		address := lan.Address{Prefix: netip.PrefixFrom(ip, 32), Label: value}
		if ip.IsLoopback() {
			address.Label = "仅本机"
		}
		opts.bind = append(opts.bind, address)
		return nil
	})
	portText := flags.String("port", strconv.Itoa(int(share.DefaultPort)), "")
	if command == "share" {
		if err := opts.parseShare(flags, args); err != nil {
			return opts, err
		}
	} else {
		flags.StringVar(&opts.directory, "dir", xdg.UserDirs.Download, "")
		lifetime := flags.String("lifetime", share.ReceiveLinkLifetime.String(), "")
		maxMiB := flags.String("max-mib", cli.AutoMaxMiB, "")
		key := flags.String("key", "", "")
		if err := flags.Parse(args); err != nil {
			return opts, err
		}
		if flags.NArg() > 0 {
			return opts, fmt.Errorf("无法识别参数 %q", flags.Arg(0))
		}
		if opts.directory == "" {
			return opts, errors.New("请用 --dir 指定接收目录")
		}
		settings, err := cli.ParseLinkSettings(*lifetime, *maxMiB, *key)
		if err != nil {
			return opts, err
		}
		opts.settings = settings
	}
	port, err := strconv.ParseUint(*portText, 10, 16)
	if err != nil {
		return opts, fmt.Errorf("--port 需要 0 到 65535 之间的十进制整数，收到 %q", *portText)
	}
	opts.port = uint16(port)
	opts.headless = opts.headless || opts.json
	if opts.strictPort && opts.port == 0 {
		return opts, errors.New("--strict-port 需要非零端口")
	}
	if !opts.headless && (opts.progress || opts.idleTimeout > 0 || command == "receive" && opts.once) {
		return opts, errors.New("--progress、--idle-timeout 和 receive --once 需要 --headless 或 --json")
	}
	return opts, nil
}

func (o *options) parseShare(flags *flag.FlagSet, args []string) error {
	lifetime := flags.String("lifetime", "never", "")

	flags.Func("max-downloads", "", func(value string) error {
		n, err := strconv.ParseUint(value, 10, 64)
		if err != nil || n == 0 {
			return fmt.Errorf("下载次数需要正整数，收到 %q", value)
		}
		o.limits.MaxRequests = n
		return nil
	})

	// FlagSet stops at the first path. Resume parsing after each path so
	// both "share --qr file" and "share file --qr" work.
	var literal []string
	if i := slices.Index(args, "--"); i >= 0 {
		args, literal = args[:i], args[i+1:]
	}
	for len(args) > 0 {
		if err := flags.Parse(args); err != nil {
			return err
		}
		if flags.NArg() == 0 {
			break
		}
		o.paths = append(o.paths, flags.Arg(0))
		args = flags.Args()[1:]
	}
	o.paths = append(o.paths, literal...)
	if len(o.paths) == 0 || slices.Contains(o.paths, "") {
		return errors.New("请指定要共享的文件或文件夹")
	}
	if *lifetime != "never" {
		d, err := time.ParseDuration(*lifetime)
		if err != nil || d <= 0 || d%time.Hour != 0 {
			return fmt.Errorf("共享有效期需要正整数小时（例如 2h）或 never，收到 %q", *lifetime)
		}
		o.limits.LifetimeHours = int64(d / time.Hour)
	}
	if o.once {
		if o.limits.MaxRequests > 1 {
			return errors.New("--once 不能与大于 1 的 --max-downloads 同时使用")
		}
		o.limits.MaxRequests = 1
	}
	return o.limits.Validate()
}
