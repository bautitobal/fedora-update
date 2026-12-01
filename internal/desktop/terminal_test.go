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

func terminalFixture(t *testing.T, names ...string) string {
	t.Helper()
	bin := t.TempDir()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	t.Setenv("TERMINAL", "")
	t.Setenv("XDG_CURRENT_DESKTOP", "Hyprland")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_DIRS", t.TempDir())
	t.Setenv("XDG_DATA_DIRS", t.TempDir())
	return bin
}
func TestKDEPreferenceRespectedInWindowManagerSession(t *testing.T) {
	terminalFixture(t, "kitty", "xdg-terminal-exec", "xterm")
	os.WriteFile(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "kdeglobals"), []byte("[General]\nTerminalApplication=kitty\nTerminalService=kitty.desktop\n"), 0600)
	cmd, err := Terminal(nil, "/app/fedora-update", "update")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cmd.Args, []string{"kitty", "--", "/app/fedora-update", "update"}) {
		t.Fatal(cmd.Args)
	}
}
func TestKDEDefaultDoesNotOverrideChosenTerminal(t *testing.T) {
	terminalFixture(t, "konsole", "kitty")
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE:Plasma")
	t.Setenv("TERMINAL", "kitty")
	cmd, err := Terminal(nil, "/app/fedora-update", "update")
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Args[0] != "kitty" {
		t.Fatal(cmd.Args)
	}
}
func TestExplicitXDGPreferenceUsesSystemLauncher(t *testing.T) {
	terminalFixture(t, "xdg-terminal-exec", "konsole", "kitty")
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	os.WriteFile(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "xdg-terminals.list"), []byte("# Default terminal\nkitty.desktop\n"), 0600)
	cmd, err := Terminal(nil, "/app/fedora-update", "update")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cmd.Args, []string{"xdg-terminal-exec", "--", "/app/fedora-update", "update"}) {
		t.Fatal(cmd.Args)
	}
}
func TestNoArbitraryXtermFallback(t *testing.T) {
	terminalFixture(t, "xterm", "xdg-terminal-exec")
	if cmd, err := Terminal(nil, "/app/fedora-update"); err == nil {
		t.Fatalf("selected an unconfigured terminal: %v", cmd.Args)
	}
}
func TestStockKDEUsesKonsole(t *testing.T) {
	terminalFixture(t, "konsole")
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	cmd, err := Terminal(nil, "/app/fedora-update")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cmd.Args, []string{"konsole", "--separate", "--nofork", "-e", "/app/fedora-update"}) {
		t.Fatal(cmd.Args)
	}
}
func TestQuotedTerminalPreferenceDoesNotInvokeShell(t *testing.T) {
	bin := terminalFixture(t, "kitty")
	t.Setenv("TERMINAL", "'"+filepath.Join(bin, "kitty")+"' --title 'literal $(touch unsafe); title'")
	cmd, err := Terminal(nil, "/app/path with spaces/fedora-update", "update")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(bin, "kitty"), "--title", "literal $(touch unsafe); title", "--", "/app/path with spaces/fedora-update", "update"}
	if !reflect.DeepEqual(cmd.Args, want) {
		t.Fatal(cmd.Args)
	}
}

func TestGNOMESavedTerminalPreference(t *testing.T) {
	bin := terminalFixture(t, "gsettings", "kitty", "ptyxis")
	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	if err := os.WriteFile(filepath.Join(bin, "gsettings"), []byte("#!/bin/sh\nprintf \"'kitty'\\n\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	cmd, err := Terminal(nil, "/app/fedora-update")
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Args[0] != "kitty" {
		t.Fatal(cmd.Args)
	}
}
