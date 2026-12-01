package updater

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Lock uses a kernel-owned advisory lock; stale files do not block future runs.
func Lock(dir string, exclusive bool) (func(), error) {
	return lockFile(dir, "operation.lock", exclusive)
}

func lockFile(dir, name string, exclusive bool) (func(), error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	mode := syscall.LOCK_SH
	if exclusive {
		mode = syscall.LOCK_EX
	}
	if err = syscall.Flock(int(f.Fd()), mode|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("busy: %w", err)
	}
	return func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN); _ = f.Close() }, nil
}

func IsBusy(err error) bool {
	return errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN)
}

// LockUpdate rejects another updater immediately, but waits for read-only
// checks to finish. The separate session lock also covers that waiting period.
func LockUpdate(ctx context.Context, dir string, waiting func()) (func(), error) {
	session, err := lockFile(dir, "update.lock", true)
	if err != nil {
		return nil, err
	}
	announced := false
	for {
		if err := ctx.Err(); err != nil {
			session()
			return nil, err
		}
		operation, err := Lock(dir, true)
		if err == nil {
			return func() { operation(); session() }, nil
		}
		if !IsBusy(err) {
			session()
			return nil, err
		}
		if !announced && waiting != nil {
			waiting()
			announced = true
		}
		select {
		case <-ctx.Done():
			session()
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}
