package updater

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const completionFile = "update-completed"

// CompletionToken changes when an updater finishes, including operations too
// short for the tray's periodic lock probe to observe. It is published before
// --hold waits for Enter, so the terminal can remain open while the icon updates.
func CompletionToken(dir string) string {
	b, _ := os.ReadFile(filepath.Join(dir, completionFile))
	return string(b)
}

func recordCompletion(dir string) error {
	f, err := os.CreateTemp(dir, ".update-completed-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := fmt.Fprintf(f, "%d-%d\n", time.Now().UnixNano(), os.Getpid()); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, completionFile))
}
