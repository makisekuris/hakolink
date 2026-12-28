package headless

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"hakolink/internal/share"
)

type Session struct {
	Ready          Event
	FileCount      int
	Once, Progress bool
	IdleTimeout    time.Duration
}

type Exit struct {
	Code   int
	Reason string
}

func transferEvent(t share.TransferEvent) Event {
	prefix := "download_"
	if t.Upload {
		prefix = "upload_"
	}
	stage := [...]string{
		share.TransferStarted: "started", share.TransferProgress: "progress",
		share.TransferCompleted: "completed", share.TransferFailed: "failed",
	}
	e := Event{Event: prefix + stage[t.Stage], TransferID: strconv.FormatUint(t.ID, 10),
		File: t.Name, IP: t.IP, Bytes: &t.Bytes, SavedPath: t.SavedPath, Error: t.Error}
	if t.Total >= 0 {
		total := uint64(t.Total)
		e.TotalBytes = &total
	}
	return e
}

// Run writes ready before consuming the queue. A client with a known receive
// key can already be sending bytes when the URL is printed.
func (cfg Session) Run(server *share.Server, changes <-chan struct{}, output Output) (Exit, error) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	if len(cfg.Ready.URLs) > 0 {
		if err := output.Write(cfg.Ready); err != nil {
			return Exit{}, err
		}
	}
	exit, err := cfg.wait(server, changes, signals, output)
	if err != nil {
		return Exit{}, err
	}
	if exit.Code == 130 || exit.Code == 143 {
		// An explicit signal cancels unfinished transfers. Close waits for
		// their final results, which go before the stopped event.
		if err := server.Close(); err != nil {
			return Exit{}, err
		}
		for _, event := range server.TakeTransfers(false).Events {
			if err := output.Write(transferEvent(event)); err != nil {
				return Exit{}, err
			}
		}
	} else {
		// All accepted bodies have finished. Give HTTP time to send receipts
		// and batch control replies. An unadmitted, stalled request cannot
		// keep the process alive indefinitely.
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := server.DrainHTTP(ctx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
			return Exit{}, err
		}
	}
	return exit, nil
}

func (cfg Session) wait(server *share.Server, changes <-chan struct{}, signals <-chan os.Signal, output Output) (Exit, error) {
	var deadline, idle, progress <-chan time.Time
	if !cfg.Ready.ExpiresAt.IsZero() {
		deadline = time.After(time.Until(cfg.Ready.ExpiresAt))
	}
	if cfg.IdleTimeout > 0 {
		idle = time.After(cfg.IdleTimeout)
	}
	if cfg.Progress {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		progress = ticker.C
	}
	var completed int
	expired := false
	for {
		var timedOut, sample bool
		select {
		case sig := <-signals:
			if sig == os.Interrupt {
				return Exit{130, "sigint"}, nil
			}
			return Exit{143, "sigterm"}, nil
		case <-progress:
			sample = true
		case <-idle:
			timedOut = true
		case <-changes:
		case <-deadline:
		}

		batch := server.TakeTransfers(sample)
		for _, event := range batch.Events {
			if err := output.Write(transferEvent(event)); err != nil {
				return Exit{}, err
			}
			if event.Stage == share.TransferCompleted {
				completed++
			}
		}
		if deadline != nil && !time.Now().Before(cfg.Ready.ExpiresAt) {
			expired, deadline = true, nil
			if err := output.Write(Event{Event: "expired"}); err != nil {
				return Exit{}, err
			}
		}
		if batch.Active > 0 {
			idle = nil
			continue
		}
		if len(batch.Events) > 0 && cfg.IdleTimeout > 0 {
			timedOut = false
			idle = time.After(cfg.IdleTimeout)
		}
		var exit Exit
		switch {
		case cfg.Once && completed == cfg.FileCount:
			exit = Exit{0, "completed"}
		case expired:
			exit = Exit{0, "expired"}
			if cfg.Once || completed == 0 {
				exit.Code = 3
			}
		case cfg.Ready.Mode == "share" && batch.OpenDownloads == 0:
			if batch.Exhausted != cfg.FileCount {
				return Exit{}, errors.New("共享文件已失效，无法继续下载")
			}
			exit = Exit{0, "limit"}
		case timedOut:
			exit = Exit{3, "idle_timeout"}
		default:
			continue
		}
		// The timeout can race the first byte. In that case an unread
		// transfer event will wake us again.
		if server.StopIfIdle() {
			return exit, nil
		}
	}
}
