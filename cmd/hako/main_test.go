package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/adrg/xdg"

	"hakolink/internal/buildinfo"
	"hakolink/internal/cli"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func TestReceiveOptions(t *testing.T) {
	defaultSettings, err := cli.ParseLinkSettings("10m", "auto", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{nil, {"receive"}, {"receive", "--key="}} {
		options, err := parseOptions(args)
		if err != nil || options.directory != xdg.UserDirs.Download || options.port != share.DefaultPort ||
			options.settings != defaultSettings {
			t.Fatalf("parseOptions(%q) = %+v, %v", args, options, err)
		}
	}
	settings, err := cli.ParseLinkSettings("never", "15360", "aB09")
	if err != nil {
		t.Fatal(err)
	}
	options, err := parseOptions([]string{"receive", "--lifetime", "never", "--max-mib", "15360", "--key", "aB09"})
	if err != nil || options.settings != settings {
		t.Fatalf("custom flags returned %+v, %v", options, err)
	}
	for _, tc := range []struct {
		port string
		want uint16
	}{{"0", 0}, {"08080", 8080}, {"65535", 65535}} {
		options, err := parseOptions([]string{"receive", "--dir", "new folder", "--port", tc.port})
		if err != nil || options.directory != "new folder" || options.port != tc.want {
			t.Fatalf("port %q: got %+v, %v", tc.port, options, err)
		}
	}
}

func TestLinuxDownloadsDirectory(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux XDG user directories")
	}
	downloads := filepath.Join(t.TempDir(), "Incoming files")
	config := t.TempDir()
	t.Cleanup(xdg.Reload) // Restore the paths after t.Setenv restores the environment.
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_DOWNLOAD_DIR", "")
	if err := os.WriteFile(filepath.Join(config, "user-dirs.dirs"),
		[]byte("XDG_DOWNLOAD_DIR=\""+downloads+"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	xdg.Reload()
	options, err := parseOptions(nil)
	if err != nil || options.directory != downloads {
		t.Fatalf("default directory = %q, %v", options.directory, err)
	}
}

func TestVersionWithoutTerminal(t *testing.T) {
	stdin, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	stdout, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}
	defer stdout.Close()

	var stderr bytes.Buffer
	if code := run([]string{"--version"}, stdin, stdout, &stderr); code != 0 {
		t.Fatalf("exit status %d, stderr %q", code, stderr.String())
	}
	data, err := os.ReadFile(stdout.Name())
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != buildinfo.Version()+"\n" || stderr.Len() != 0 {
		t.Fatalf("stdout %q, stderr %q", data, stderr.String())
	}
}

func TestCommandDiagnostics(t *testing.T) {
	stdin, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	destination := filepath.Join(t.TempDir(), "inbox")
	for _, tc := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"help", []string{"--help"}, 0, "--dir"},
		{"receive usage", []string{"--help"}, 0, "hako [receive]"},
		{"share usage", []string{"--help"}, 0, "hako share"},
		{"version usage", []string{"--help"}, 0, "hako --version"},
		{"share help", []string{"share", "--help"}, 0, "--max-downloads"},
		{"share missing paths", []string{"share", "--qr"}, 2, "文件或文件夹"},
		{"empty path", []string{"share", ""}, 2, "文件或文件夹"},
		{"share fractional hour", []string{"share", "file", "--lifetime", "90m"}, 2, "有效期"},
		{"share zero duration", []string{"share", "file", "--lifetime=0h"}, 2, "有效期"},
		{"share duration overflow", []string{"share", "file", "--lifetime=3000000h"}, 2, "有效期"},
		{"share zero downloads", []string{"share", "file", "--max-downloads=0"}, 2, "下载次数"},
		{"share downloads overflow", []string{"share", "file", "--max-downloads=18446744073709551616"}, 2, "下载次数"},
		{"share once conflict", []string{"share", "--once", "file", "--max-downloads=2"}, 2, "--once"},
		{"share nonterminal", []string{"share", destination}, 1, "交互终端"},
		{"share with receive flags", []string{"share", "file", "--key", "abc1"}, 2, "key"},
		{"interactive receive once", []string{"receive", "--once"}, 2, "once"},
		{"receive help", []string{"receive", "-h"}, 0, "--port"},
		{"permanent link help", []string{"receive", "--help"}, 0, share.ReceiveNoExpiryNotice},
		{"limit help", []string{"--help"}, 0, "--max-mib"},
		{"key help", []string{"--help"}, 0, "--key KEY"},
		{"negative port", []string{"receive", "--port", "-1"}, 2, `"-1"`},
		{"port overflow", []string{"receive", "--port", "65536"}, 2, `"65536"`},
		{"non-numeric port", []string{"receive", "--port", "http"}, 2, `"http"`},
		{"duration syntax", []string{"--lifetime", "15"}, 2, "有效期"},
		{"zero duration", []string{"--lifetime", "0s"}, 2, "有效期"},
		{"negative duration", []string{"--lifetime", "-3m"}, 2, "有效期"},
		{"empty limit", []string{"--max-mib="}, 2, "单文件上限"},
		{"zero limit", []string{"--max-mib", "0"}, 2, "单文件上限"},
		{"limit overflow", []string{"--max-mib", "8796093022208"}, 2, "单文件上限"},
		{"invalid key", []string{"receive", "--dir", destination, "--key", " aB09"}, 2, "接收码必须"},
		{"empty directory", []string{"receive", "--dir="}, 2, "请用 --dir"},
		{"unexpected argument", []string{"receive", "extra"}, 2, "extra"},
		{"unknown command", []string{"send"}, 2, "send"},
		{"unknown option", []string{"receive", "--other"}, 2, "other"},
		{"nonterminal", []string{"receive", "--dir", destination}, 1, "交互终端"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, err := os.CreateTemp(t.TempDir(), "stdout")
			if err != nil {
				t.Fatal(err)
			}
			defer stdout.Close()
			var stderr bytes.Buffer
			if code := run(tc.args, stdin, stdout, &stderr); code != tc.code {
				t.Fatalf("exit status %d, want %d", code, tc.code)
			}
			data, err := os.ReadFile(stdout.Name())
			if err != nil {
				t.Fatal(err)
			}
			message, unused := string(data), stderr.String()
			if tc.code != 0 {
				message, unused = unused, message
			}
			if !strings.Contains(message, tc.want) || !strings.Contains(message, "用法") || unused != "" {
				t.Fatalf("stdout %q, stderr %q", data, stderr.String())
			}
		})
	}
	if _, err := os.Stat(destination); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("receive created a directory without a terminal: %v", err)
	}
}

func TestShareOptions(t *testing.T) {
	opts, err := parseOptions([]string{"share", "--port", "0", "a file", "--qr", "--lifetime=2h", "folder", "--max-downloads", "3", "--", "-report", "--once"})
	if err != nil || opts.port != 0 || !opts.qr || opts.once || opts.limits != (history.ShareLimits{LifetimeHours: 2, MaxRequests: 3}) ||
		!slices.Equal(opts.paths, []string{"a file", "folder", "-report", "--once"}) {
		t.Fatalf("mixed flags and literal paths = %+v, %v", opts, err)
	}
	for _, args := range [][]string{{"share", "file", "--once"}, {"share", "--once", "--lifetime=never", "file"}} {
		opts, err := parseOptions(args)
		if err != nil || opts.port != share.DefaultPort || !opts.once || !opts.limits.SingleUse() || opts.limits.LifetimeHours != 0 {
			t.Fatalf("parseOptions(%q) = %+v, %v", args, opts, err)
		}
	}
	for _, args := range [][]string{{"--qr"}, {"receive", "--qr"}} {
		opts, err := parseOptions(args)
		if err != nil || !opts.qr || len(opts.paths) != 0 {
			t.Fatalf("parseOptions(%q) = %+v, %v", args, opts, err)
		}
	}
}
