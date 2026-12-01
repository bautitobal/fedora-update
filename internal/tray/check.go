package tray

import (
	"context"

	"github.com/bautitobal/fedora-update/internal/updater"
)

type checkResult struct {
	report updater.Report
	err    error
}

type checkJob struct {
	cancel context.CancelFunc
	done   <-chan checkResult
}

func startCheck(parent context.Context, e *updater.Engine) *checkJob {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan checkResult, 1)
	go func() {
		unlock, err := updater.Lock(e.Cache, false)
		if err != nil {
			done <- checkResult{err: err}
			return
		}
		report := e.Check(ctx)
		// Observing completion must also guarantee that an updater can acquire
		// the lock. Publishing before a deferred unlock introduces a race.
		unlock()
		done <- checkResult{report: report}
	}()
	return &checkJob{cancel: cancel, done: done}
}
