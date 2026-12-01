package desktop

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Terminal receives an argv prefix, never a shell command. Automatic selection
// follows explicit user preferences before considering desktop defaults.
func Terminal(config []string, binary string, args ...string) (*exec.Cmd, error) {
	payload := append([]string{binary}, args...)
	if len(config) > 0 {
		return command(config, payload)
	}
	if value := strings.TrimSpace(os.Getenv("TERMINAL")); value != "" {
		return preferredTerminal(value, payload)
	}
	if hasXDGPreference() {
		if _, err := exec.LookPath("xdg-terminal-exec"); err != nil {
			return nil, fmt.Errorf("xdg-terminal-exec is required for the configured default terminal: %w", err)
		}
		return command([]string{"xdg-terminal-exec", "--"}, payload)
	}
	desktops := strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP"))
	kde := kdeTerminal()
	if strings.Contains(desktops, "kde") {
		if kde != "" {
			return preferredTerminal(kde, payload)
		}
		return command([]string{"konsole", "--separate", "--nofork", "-e"}, payload)
	}
	if strings.Contains(desktops, "xfce") {
		return command([]string{"exo-open", "--launch", "TerminalEmulator"}, payload)
	}
	if strings.Contains(desktops, "gnome") {
		if preference := settingsTerminal("org.gnome.desktop.default-applications.terminal"); preference != "" {
			return preferredTerminal(preference, payload)
		}
		for _, prefix := range [][]string{{"ptyxis", "--standalone", "--wait", "--"}, {"kgx", "--wait", "--"}, {"gnome-terminal", "--wait", "--"}} {
			if _, err := exec.LookPath(prefix[0]); err == nil {
				return command(prefix, payload)
			}
		}
	}
	if strings.Contains(desktops, "mate") {
		if preference := settingsTerminal("org.mate.applications-terminal"); preference != "" {
			return preferredTerminal(preference, payload)
		}
		return command([]string{"mate-terminal", "--disable-factory", "-x"}, payload)
	}
	// KDE's saved preference is also useful in window-manager sessions that
	// share the same user configuration but have no XDG terminal preference.
	if kde != "" {
		return preferredTerminal(kde, payload)
	}
	return nil, fmt.Errorf("no default terminal configured; set TERMINAL, xdg-terminals.list, or the terminal array in config.json")
}

func settingsTerminal(schema string) string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gsettings", "get", schema, "exec")
	cmd.WaitDelay = 500 * time.Millisecond
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	// gsettings prints a quoted GVariant string. Unquote the string, then let
	// preferredTerminal parse its argv without evaluating any shell syntax.
	values, err := splitCommand(strings.TrimSpace(string(out)))
	if err != nil || len(values) != 1 {
		return ""
	}
	return values[0]
}
func command(prefix, payload []string) (*exec.Cmd, error) {
	if len(prefix) == 0 || prefix[0] == "" {
		return nil, fmt.Errorf("empty terminal command")
	}
	if _, err := exec.LookPath(prefix[0]); err != nil {
		return nil, err
	}
	argv := append(append([]string{}, prefix[1:]...), payload...)
	return exec.Command(prefix[0], argv...), nil
}
func preferredTerminal(value string, payload []string) (*exec.Cmd, error) {
	argv, err := splitCommand(value)
	if err != nil {
		return nil, err
	}
	if len(argv) == 0 {
		return nil, fmt.Errorf("empty terminal preference")
	}
	var flags []string
	switch filepath.Base(argv[0]) {
	case "konsole":
		flags = []string{"--separate", "--nofork", "-e"}
	case "gnome-terminal":
		flags = []string{"--wait", "--"}
	case "ptyxis":
		flags = []string{"--standalone", "--wait", "--"}
	case "kgx":
		flags = []string{"--wait", "--"}
	case "foot", "kitty":
		flags = []string{"--"}
	case "wezterm":
		flags = []string{"start", "--always-new-process", "--"}
	case "xfce4-terminal":
		flags = []string{"--disable-server", "-x"}
	case "mate-terminal":
		flags = []string{"--disable-factory", "-x"}
	default:
		flags = []string{"-e"}
	}
	// A preference can already include its command separator.
	last := argv[len(argv)-1]
	if last != "-e" && last != "-x" && last != "--" {
		argv = append(argv, flags...)
	}
	return command(argv, payload)
}
func configDirs() []string {
	home, _ := os.UserConfigDir()
	dirs := []string{home}
	extra := os.Getenv("XDG_CONFIG_DIRS")
	if extra == "" {
		extra = "/etc/xdg"
	}
	for _, dir := range filepath.SplitList(extra) {
		if dir != "" {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}
func hasXDGPreference() bool {
	dirs := configDirs()
	data := os.Getenv("XDG_DATA_DIRS")
	if data == "" {
		data = "/usr/local/share:/usr/share"
	}
	for _, dir := range filepath.SplitList(data) {
		if dir != "" {
			dirs = append(dirs, filepath.Join(dir, "xdg-terminal-exec"))
		}
	}
	names := []string{}
	for _, desktop := range strings.Split(strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP")), ":") {
		if desktop != "" {
			names = append(names, desktop+"-xdg-terminals.list")
		}
	}
	names = append(names, "xdg-terminals.list")
	for _, dir := range dirs {
		for _, name := range names {
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				continue
			}
			for _, line := range strings.Split(string(b), "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.ContainsAny(line[:1], "#+-/") {
					continue
				}
				if strings.Contains(line, ".desktop") {
					return true
				}
			}
		}
	}
	return false
}
func kdeTerminal() string {
	for _, dir := range configDirs() {
		b, err := os.ReadFile(filepath.Join(dir, "kdeglobals"))
		if err != nil {
			continue
		}
		section := ""
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "[") {
				section = line
				continue
			}
			if section != "[General]" {
				continue
			}
			key, value, ok := strings.Cut(line, "=")
			if ok && strings.TrimSpace(key) == "TerminalApplication" && strings.TrimSpace(value) != "" {
				return strings.TrimSpace(value)
			}
		}
	}
	return ""
}

// Split quoted argv preferences without evaluating expansions, substitutions,
// pipes or redirects. These values are never executed by a shell.
func splitCommand(value string) ([]string, error) {
	var argv []string
	var word strings.Builder
	var quote rune
	escaped, started := false, false
	for _, r := range value {
		if escaped {
			word.WriteRune(r)
			escaped = false
			started = true
			continue
		}
		if r == '\\' && quote != '\'' {
			escaped = true
			started = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
			started = true
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			started = true
			continue
		}
		if r == ' ' || r == '\t' || r == '\n' {
			if started {
				argv = append(argv, word.String())
				word.Reset()
				started = false
			}
			continue
		}
		word.WriteRune(r)
		started = true
	}
	if quote != 0 || escaped {
		return nil, fmt.Errorf("invalid quoted terminal preference")
	}
	if started {
		argv = append(argv, word.String())
	}
	return argv, nil
}
