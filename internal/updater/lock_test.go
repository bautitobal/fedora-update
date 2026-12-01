package updater

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestUpdaterWaitsForCheckButRejectsOtherUpdater(t *testing.T) {
	dir := t.TempDir()
	check, err := Lock(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	waiting := make(chan struct{})
	acquired := make(chan func(), 1)
	failed := make(chan error, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	go func() {
		unlock, err := LockUpdate(ctx, dir, func() { close(waiting) })
		if err != nil {
			failed <- err
			return
		}
		acquired <- unlock
	}()
	select {
	case <-waiting:
	case <-ctx.Done():
		check()
		t.Fatal("updater did not wait for the check")
	}
	if release, err := LockUpdate(ctx, dir, nil); err == nil {
		release()
		check()
		t.Fatal("second updater was allowed")
	} else if !IsBusy(err) {
		check()
		t.Fatal(err)
	}
	check()
	select {
	case release := <-acquired:
		if unlock, err := Lock(dir, false); err == nil {
			unlock()
			release()
			t.Fatal("check allowed during update")
		}
		release()
	case err := <-failed:
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal("updater did not proceed after check finished")
	}
	release, err := LockUpdate(ctx, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	release()
}
func TestCancelledLockWaitReleasesUpdateSession(t *testing.T) {
	dir := t.TempDir()
	check, err := Lock(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	_, err = LockUpdate(ctx, dir, cancel)
	check()
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	release, err := LockUpdate(context.Background(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	release()
}
