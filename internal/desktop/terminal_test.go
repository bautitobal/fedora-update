package desktop

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestTerminalArgvPreservesPaths(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "terminal")
	os.WriteFile(exe, []byte("#!/bin/sh\n"), 0700)
	binary := "/tmp/name with spaces/$(touch injected); fedora-update"
	cmd, err := Terminal([]string{exe, "--new", "-e"}, binary, "--config", "/tmp/config file.json", "update", "--hold")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{exe, "--new", "-e", binary, "--config", "/tmp/config file.json", "update", "--hold"}
	if !reflect.DeepEqual(cmd.Args, want) {
		t.Fatal(cmd.Args)
	}
}
