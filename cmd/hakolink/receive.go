package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"lanshare/internal/history"
	"lanshare/internal/lan"
	"lanshare/internal/share"
	"lanshare/internal/tui"
)

func receive(options receiveOptions, stdin, stdout *os.File) (err error) {
	directory, err := filepath.Abs(options.directory)
	if err != nil {
		return fmt.Errorf("无法确定接收目录 %q（%w）", options.directory, err)
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return fmt.Errorf("无法创建接收目录（%w）", err)
	}
	store, err := history.Open("")
	if err != nil {
		return err
	}
	addresses, discoverErr := lan.Discover()
	server, err := share.Start(addresses, options.port, store)
	if err != nil {
		return fmt.Errorf("无法启动接收服务（%w）", errors.Join(err, discoverErr))
	}
	defer func() { err = errors.Join(err, server.Close()) }()
	networkIssue := errors.Join(discoverErr, errors.Join(server.BindFailures()...))
	receiver, err := tui.New(server, directory, options.settings, networkIssue)
	if err != nil {
		return fmt.Errorf("无法开启接收链接（%w）", err)
	}
	_, err = tea.NewProgram(receiver, tea.WithInput(stdin), tea.WithOutput(stdout)).Run()
	if errors.Is(err, tea.ErrInterrupted) {
		return nil
	}
	return err
}
