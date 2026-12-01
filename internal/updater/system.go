package updater

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

type System struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	DNF     string `json:"dnf"`
	DNF5    bool   `json:"dnf5"`
}

func ParseOSRelease(data string) map[string]string {
	result := map[string]string{}
	s := bufio.NewScanner(strings.NewReader(data))
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if strings.HasPrefix(v, `"`) {
			if value, e := strconv.Unquote(v); e == nil {
				v = value
			}
		} else {
			v = strings.Trim(v, "'")
		}
		result[k] = v
	}
	return result
}
func DetectSystem() (System, error) {
	b, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return System{}, err
	}
	r := ParseOSRelease(string(b))
	if r["ID"] != "fedora" {
		return System{}, fmt.Errorf("unsupported distribution: %s", r["ID"])
	}
	if _, err := os.Stat("/run/ostree-booted"); err == nil {
		return System{}, fmt.Errorf("atomic")
	}
	s := System{Name: r["PRETTY_NAME"], Version: r["VERSION_ID"]}
	if p, e := exec.LookPath("dnf5"); e == nil {
		s.DNF = p
		s.DNF5 = true
		return s, nil
	}
	if p, e := exec.LookPath("dnf"); e == nil {
		s.DNF = p
		return s, nil
	}
	return s, fmt.Errorf("DNF is not installed")
}
