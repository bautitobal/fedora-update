package desktop

import (
	"fmt"
	"os"
	"os/exec"
)

// Terminal receives an argv prefix, never a shell command. The updater's path
// stays a single argument even when it contains spaces or shell metacharacters.
func Terminal(config []string, binary string, args ...string) (*exec.Cmd, error) {
	payload := append([]string{binary}, args...)
	if len(config) > 0 {
		if _, err := exec.LookPath(config[0]); err != nil {
			return nil, err
		}
		return exec.Command(config[0], append(append([]string{}, config[1:]...), payload...)...), nil
	}
	choices := [][]string{
		{"xdg-terminal-exec"},
		{"konsole", "--separate", "--nofork", "-e"},
		{"gnome-terminal", "--wait", "--"},
		{"ptyxis", "--standalone", "--wait", "--"},
		{"kgx", "--wait", "--"},
		{"foot", "--"}, {"kitty", "--"}, {"alacritty", "-e"},
		{"wezterm", "start", "--always-new-process", "--"},
		{"xfce4-terminal", "--disable-server", "-x"}, {"mate-terminal", "--disable-factory", "-x"},
		{"xterm", "-e"},
	}
	// Prefer the native KDE terminal where it is explicitly selected.
	if os.Getenv("XDG_CURRENT_DESKTOP") == "KDE" {
		choices[0], choices[1] = choices[1], choices[0]
	}
	for _, choice := range choices {
		if _, err := exec.LookPath(choice[0]); err == nil {
			return exec.Command(choice[0], append(choice[1:], payload...)...), nil
		}
	}
	return nil, fmt.Errorf("no terminal found")
}
