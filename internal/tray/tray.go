// Package tray implements StatusNotifierItem and DBusMenu using GIO. Package
// discovery, scheduling and user interaction live in Go; bridge.c transports
// the desktop protocol without a toolkit window or a separate helper process.
package tray

/*
#cgo pkg-config: gio-2.0
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"context"
	"fmt"
	"log"
	"os"
	"runtime"
	"time"
	"unsafe"

	"github.com/bautitobal/fedora-update/internal/desktop"
	"github.com/bautitobal/fedora-update/internal/i18n"
	"github.com/bautitobal/fedora-update/internal/updater"
)

func setState(t *C.FuTray, title string, attention bool) {
	s := C.CString(title)
	defer C.free(unsafe.Pointer(s))
	icon := iconARGB(attention)
	C.fu_tray_update(t, s, (*C.uchar)(unsafe.Pointer(&icon[0])), C.int(len(icon)))
}
func notify(t *C.FuTray, message string) {
	s := C.CString(message)
	defer C.free(unsafe.Pointer(s))
	C.fu_tray_notify(t, s)
}

func Run(ctx context.Context, e *updater.Engine, l i18n.Locale, configPath string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var message *C.char
	t := C.fu_tray_new(&message)
	if t == nil {
		defer C.free(unsafe.Pointer(message))
		return fmt.Errorf("tray: %s", C.GoString(message))
	}
	defer C.fu_tray_free(t)
	labels := []*C.char{C.CString(l.Text("open")), C.CString(l.Text("check")), C.CString(l.Text("quit"))}
	C.fu_tray_labels(t, labels[0], labels[1], labels[2])
	for _, s := range labels {
		C.free(unsafe.Pointer(s))
	}
	setState(t, l.Text("checking"), false)
	var results <-chan checkResult
	var current *checkJob
	defer func() {
		if current != nil {
			current.cancel()
		}
	}()
	closed := make(chan error, 1)
	terminalOpen, pendingOpen := false, false
	checkAgain := false
	requestCheck := func() {
		if current != nil || pendingOpen {
			checkAgain = true
			return
		}
		checkAgain = false
		current = startCheck(ctx, e)
		results = current.done
	}
	openTerminal := func() {
		binary, err := os.Executable()
		if err != nil {
			notify(t, err.Error())
			return
		}
		cmd, err := desktop.Terminal(e.Config.Terminal, binary, "--config", configPath, "update", "--hold")
		if err != nil {
			notify(t, l.Text("terminal"))
			log.Print(err)
			return
		}
		cmd.Stderr = os.Stderr
		if err = cmd.Start(); err != nil {
			notify(t, err.Error())
			return
		}
		terminalOpen = true
		go func() { closed <- cmd.Wait() }()
	}
	lastCompletion := updater.CompletionToken(e.Cache)
	requestCheck()
	interval, _ := time.ParseDuration(e.Config.Interval)
	timer := time.NewTicker(interval)
	defer timer.Stop()
	poll := time.NewTicker(75 * time.Millisecond)
	defer poll.Stop()
	// Poll the lock as well, so updates started directly from a terminal refresh
	// the icon when the transaction finishes.
	refresh := time.NewTicker(time.Second)
	defer refresh.Stop()
	observedUpdate := false
	lastFingerprint := ""
	attention := false
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-timer.C:
			requestCheck()
		case result := <-results:
			current.cancel()
			current, results = nil, nil
			if ctx.Err() != nil {
				return nil
			}
			if pendingOpen {
				pendingOpen = false
				checkAgain = false
				openTerminal()
				continue
			}
			if result.err != nil {
				if updater.IsBusy(result.err) {
					observedUpdate = true
					setState(t, l.Text("busy"), attention)
				} else {
					log.Print(result.err)
					setState(t, l.Text("failed"), attention)
				}
				if checkAgain {
					requestCheck()
				}
				continue
			}
			r := result.report
			title := l.Text("current")
			hasUpdates := len(r.Packages) > 0
			// A failed recheck cannot confirm that previously pending updates
			// disappeared. Clear the arrow only after a complete, clean check.
			if len(r.Errors) == 0 || hasUpdates {
				attention = hasUpdates
			}
			if hasUpdates {
				title = l.Text("available", len(r.Packages))
			}
			if len(r.Errors) > 0 {
				if hasUpdates {
					title += " · " + l.Text("failed")
				} else {
					title = l.Text("failed")
				}
				for _, err := range r.Errors {
					log.Print(err)
				}
			}
			if r.DNFNeedsKeyImport {
				title = l.Text("key_required")
			}
			setState(t, title, attention)
			fingerprint := fmt.Sprint(r.Packages, r.Errors)
			if e.Config.Notifications && (attention || len(r.Errors) > 0) && fingerprint != lastFingerprint {
				notify(t, title)
			}
			lastFingerprint = fingerprint
			if checkAgain {
				requestCheck()
			}
		case err := <-closed:
			terminalOpen = false
			if err != nil {
				log.Printf("terminal: %v", err)
			}
			requestCheck()
		case <-refresh.C:
			completion := updater.CompletionToken(e.Cache)
			needsRefresh := completion != lastCompletion
			lastCompletion = completion
			unlock, err := updater.Lock(e.Cache, false)
			if err != nil {
				if updater.IsBusy(err) {
					observedUpdate = true
				}
				continue
			}
			unlock()
			if observedUpdate {
				observedUpdate = false
				needsRefresh = true
			}
			if needsRefresh {
				requestCheck()
			}
		case <-poll.C:
			action := int(C.fu_tray_poll(t))
			if action < 0 {
				return fmt.Errorf("session bus disconnected")
			}
			switch action {
			case 1:
				if terminalOpen || pendingOpen {
					continue
				}
				if current != nil {
					pendingOpen = true
					current.cancel()
					setState(t, l.Text("waiting_check"), attention)
				} else {
					openTerminal()
				}
			case 2:
				requestCheck()
			case 3:
				return nil
			}
		}
	}
}
