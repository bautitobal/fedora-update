package updater

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompletionTokenChangesForFastUpdates(t *testing.T) {
	dir := t.TempDir()
	if CompletionToken(dir) != "" {
		t.Fatal("unexpected initial completion")
	}
	if err := recordCompletion(dir); err != nil {
		t.Fatal(err)
	}
	first := CompletionToken(dir)
	if first == "" {
		t.Fatal("missing completion token")
	}
	if err := recordCompletion(dir); err != nil {
		t.Fatal(err)
	}
	if CompletionToken(dir) == first {
		t.Fatal("fast operations share a completion token")
	}
	files, err := filepath.Glob(filepath.Join(dir, ".update-completed-*"))
	if err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
	info, err := os.Stat(filepath.Join(dir, completionFile))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("completion mode: %v", info.Mode())
	}
}

func TestUpdatePublishesCompletionBeforeTerminalCloses(t *testing.T) {
	for _, failed := range []bool{false, true} {
		name := "cancelled"
		result := Result{Out: fixture, Code: 100}
		if failed {
			name = "failed"
			result = Result{Code: 1, Err: "offline"}
		}
		t.Run(name, func(t *testing.T) {
			f := &fakeRunner{results: []Result{{Out: `[]`}, result}}
			e := engineForTest(t, f)
			e.Config.Flatpak = false
			err := e.Update(context.Background(), strings.NewReader("n\n"), io.Discard, io.Discard, "en")
			if (err != nil) != failed {
				t.Fatal(err)
			}
			if CompletionToken(e.Cache) == "" {
				t.Fatal("tray will not see completion until terminal exit")
			}
			unlock, err := Lock(e.Cache, false)
			if err != nil {
				t.Fatal("operation lock still held after completion", err)
			}
			unlock()
		})
	}
}
