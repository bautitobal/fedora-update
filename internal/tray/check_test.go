package tray

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/bautitobal/fedora-update/internal/updater"
)

type blockedRunner struct {
	started chan struct{}
	first   bool
}

func (r *blockedRunner) Capture(ctx context.Context, _ string, _ ...string) updater.Result {
	if !r.first {
		r.first = true
		close(r.started)
	}
	<-ctx.Done()
	return updater.Result{Code: 1, Err: ctx.Err().Error()}
}
func (*blockedRunner) Interactive(context.Context, io.Reader, io.Writer, io.Writer, string, ...string) error {
	return nil
}
func TestCancelledTrayCheckReleasesLockBeforeCompletion(t *testing.T) {
	runner := &blockedRunner{started: make(chan struct{})}
	config := updater.DefaultConfig()
	config.Flatpak = false
	engine := &updater.Engine{Runner: runner, System: updater.System{DNF: "dnf5", DNF5: true}, Config: config, Cache: t.TempDir()}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	job := startCheck(ctx, engine)
	defer job.cancel()
	select {
	case <-runner.started:
	case <-ctx.Done():
		t.Fatal("check did not start")
	}
	if unlock, err := updater.Lock(engine.Cache, true); err == nil {
		unlock()
		t.Fatal("check did not acquire its lock")
	}
	job.cancel()
	select {
	case <-job.done:
	case <-ctx.Done():
		t.Fatal("cancelled check did not finish")
	}
	// This is the same point at which the tray launches the updater terminal.
	unlock, err := updater.Lock(engine.Cache, true)
	if err != nil {
		t.Fatalf("completion published before releasing lock: %v", err)
	}
	unlock()
}
