package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"hakolink/internal/headless"
	"hakolink/internal/history"
	"hakolink/internal/lan"
	"hakolink/internal/networkview"
	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
	"hakolink/internal/tui"
)

func runService(opts options, stdin, stdout *os.File, output headless.Output) (exit headless.Exit, err error) {
	store, err := history.Open("")
	if err != nil {
		return exit, err
	}
	addresses := opts.bind
	var discoverErr error
	if len(addresses) == 0 {
		addresses, discoverErr = lan.Discover()
	}
	listen := share.ListenOptions{Exact: len(opts.bind) > 0, StrictPort: opts.strictPort}
	server, err := share.StartWithOptions(addresses, opts.port, store, listen)
	if err != nil {
		return exit, fmt.Errorf("无法启动共享服务（%w）", errors.Join(err, discoverErr))
	}
	defer func() { err = errors.Join(err, server.Close()) }()
	networkIssue := errors.Join(discoverErr, errors.Join(server.BindFailures()...))
	var changes <-chan struct{}
	var model tea.Model
	if opts.headless {
		changes = server.WatchTransfers()
		if networkIssue != nil {
			if _, err := fmt.Fprintln(output.Stderr, "网络提示", transferfmt.TerminalText(networkIssue.Error())); err != nil {
				return exit, err
			}
		}
	}
	session := headless.Session{Once: opts.once, Progress: opts.progress, IdleTimeout: opts.idleTimeout, FileCount: 1}
	ready := &session.Ready
	ready.Event, ready.Port = "ready", server.Port()
	var path string
	if len(opts.paths) > 0 {
		path, err = publishPaths(context.Background(), server, opts.paths, opts.limits)
		if err != nil {
			return exit, fmt.Errorf("无法共享文件（%w）", err)
		}
		if opts.headless {
			ready.Mode, ready.MaxDownloads = "share", opts.limits.MaxRequests
			files := store.Files()
			session.FileCount = len(files)
			ready.ExpiresAt = files[0].File.ExpiresAt()
		} else {
			model = tui.NewShare(server, store, path, networkIssue, opts.qr, opts.once)
		}
	} else {
		directory, err := filepath.Abs(opts.directory)
		if err != nil {
			return exit, fmt.Errorf("无法确定接收目录 %q（%w）", opts.directory, err)
		}
		if err := os.MkdirAll(directory, 0700); err != nil {
			return exit, fmt.Errorf("无法创建接收目录（%w）", err)
		}
		if opts.headless {
			path, _, err = opts.settings.Open(server, directory, opts.once)
			if err == nil {
				link := server.ReceiveSnapshot()[0]
				ready.Mode, ready.ExpiresAt, ready.MaxBytes = "receive", link.ExpiresAt, link.MaxBytes
			}
		} else {
			model, err = tui.NewReceiver(server, directory, opts.settings, networkIssue, opts.qr)
		}
		if err != nil {
			return exit, fmt.Errorf("无法开启接收链接（%w）", err)
		}
	}
	if opts.headless {
		links := server.Links(path)
		if !listen.Exact {
			links, _ = networkview.GroupLinks(links, nil)
		}
		for _, link := range links {
			ready.URLs = append(ready.URLs, link.URL)
		}
		return session.Run(server, changes, output)
	}
	_, err = tea.NewProgram(model, tea.WithInput(stdin), tea.WithOutput(stdout)).Run()
	if errors.Is(err, tea.ErrInterrupted) {
		return exit, nil
	}
	return exit, err
}
