package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Package struct {
	Name       string `json:"name"`
	Arch       string `json:"arch"`
	Version    string `json:"evr"`
	Repository string `json:"repository"`
	Scope      string `json:"scope"`
}
type Repository struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type Report struct {
	System            System       `json:"system"`
	CheckedAt         time.Time    `json:"checked_at"`
	Repositories      []Repository `json:"repositories"`
	Packages          []Package    `json:"packages"`
	Errors            []string     `json:"errors"`
	FlatpakMissing    bool         `json:"flatpak_missing"`
	DNFNeedsKeyImport bool         `json:"dnf_needs_key_import,omitempty"`
}
type Engine struct {
	Runner           Runner
	System           System
	Config           Config
	Cache            string
	FlatpakPath      string
	InstallationsDir string
}

func NewEngine(s System, c Config) *Engine {
	fp, _ := exec.LookPath("flatpak")
	return &Engine{ExecRunner{}, s, c, CacheDir(), fp, "/etc/flatpak/installations.d"}
}
func (e *Engine) dnfArgs() []string {
	return []string{"--quiet", "--color=never", "--setopt=logdir=" + filepath.Join(e.Cache, "dnf"), "--setopt=cachedir=" + filepath.Join(e.Cache, "dnf", "cache"), "--setopt=*.skip_if_unavailable=False"}
}
func (e *Engine) Check(ctx context.Context) Report {
	timeout, _ := time.ParseDuration(e.Config.Timeout)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	report := Report{System: e.System, CheckedAt: time.Now(), Repositories: []Repository{}, Packages: []Package{}, Errors: []string{}}
	if err := os.MkdirAll(filepath.Join(e.Cache, "dnf"), 0700); err != nil {
		report.Errors = append(report.Errors, err.Error())
		return report
	}
	// Background discovery must never accept a new signing key or wait for input.
	args := append(e.dnfArgs(), "--assumeno")
	var repoResult Result
	if e.System.DNF5 {
		repoResult = e.Runner.Capture(ctx, e.System.DNF, append(args, "repo", "list", "--enabled", "--json")...)
		if repoResult.Code == 0 {
			if err := json.Unmarshal([]byte(repoResult.Out), &report.Repositories); err != nil {
				report.Errors = append(report.Errors, "DNF repositories: "+err.Error())
			}
		}
	} else {
		repoResult = e.Runner.Capture(ctx, e.System.DNF, append(args, "repolist", "--enabled")...)
		for _, line := range strings.Split(repoResult.Out, "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 2 && fields[0] != "repo" {
				report.Repositories = append(report.Repositories, Repository{fields[0], strings.Join(fields[1:], " ")})
			}
		}
	}
	if repoResult.Code != 0 {
		report.Errors = append(report.Errors, resultError("DNF repositories", repoResult).Error())
		report.DNFNeedsKeyImport = needsKeyImport(repoResult)
	}
	command := []string{"--refresh", "check-upgrade", "--json"}
	if !e.System.DNF5 {
		command = []string{"--refresh", "check-update"}
	}
	result := e.Runner.Capture(ctx, e.System.DNF, append(append(e.dnfArgs(), "--assumeno"), command...)...)
	if result.Code != 0 && result.Code != 100 {
		report.Errors = append(report.Errors, resultError("DNF", result).Error())
		report.DNFNeedsKeyImport = report.DNFNeedsKeyImport || needsKeyImport(result)
	} else {
		var pkgs []Package
		var err error
		if e.System.DNF5 {
			pkgs, err = ParseDNF5(result.Out)
		} else {
			pkgs, err = ParseDNF4(result.Out)
		}
		if err != nil {
			report.Errors = append(report.Errors, err.Error())
		} else {
			report.Packages = append(report.Packages, pkgs...)
		}
	}
	if e.Config.Flatpak {
		if e.FlatpakPath == "" {
			report.FlatpakMissing = true
		} else {
			scopes, err := FlatpakScopes(e.InstallationsDir)
			if err != nil {
				report.Errors = append(report.Errors, err.Error())
			}
			for _, scope := range scopes {
				r := e.Runner.Capture(ctx, e.FlatpakPath, "remote-ls", scope.Arg, "--updates", "--all", "--arch=*", "--columns=ref,version,origin")
				if r.Code != 0 {
					report.Errors = append(report.Errors, resultError("Flatpak "+scope.Name, r).Error())
					continue
				}
				pkgs, err := ParseFlatpak(r.Out, scope.Name)
				if err != nil {
					report.Errors = append(report.Errors, err.Error())
					continue
				}
				report.Packages = append(report.Packages, pkgs...)
			}
		}
	}
	sort.Slice(report.Repositories, func(i, j int) bool { return report.Repositories[i].ID < report.Repositories[j].ID })
	sort.Slice(report.Packages, func(i, j int) bool {
		a, b := report.Packages[i], report.Packages[j]
		return a.Scope+a.Name+a.Arch < b.Scope+b.Name+b.Arch
	})
	return report
}

// Discovery runs under the C locale. With --assumeno, DNF can suppress the key
// import prompt and report only a missing metadata signing key. Both forms can
// offer an interactive refresh; other signature failures remain errors.
func needsKeyImport(r Result) bool {
	text := r.Out + "\n" + r.Err
	return strings.Contains(text, "Importing OpenPGP key") ||
		strings.Contains(text, "Importing GPG key") ||
		(strings.Contains(text, "repomd.xml") && strings.Contains(text, "Signing key not found"))
}
func ParseDNF5(output string) ([]Package, error) {
	var sections map[string][]Package
	if err := json.Unmarshal([]byte(output), &sections); err != nil || sections == nil {
		return nil, fmt.Errorf("invalid DNF5 JSON output")
	}
	seen := map[string]bool{}
	var packages []Package
	for _, entries := range sections {
		for _, p := range entries {
			if p.Name == "" || p.Arch == "" || p.Version == "" || p.Repository == "" {
				return nil, fmt.Errorf("incomplete DNF5 package entry")
			}
			p.Scope = "rpm"
			key := p.Name + "." + p.Arch + "=" + p.Version
			if !seen[key] {
				packages = append(packages, p)
				seen[key] = true
			}
		}
	}
	return packages, nil
}
func ParseDNF4(output string) ([]Package, error) {
	var packages []Package
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Obsoleting Packages") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return nil, fmt.Errorf("unrecognized DNF4 output: %s", line)
		}
		dot := strings.LastIndexByte(fields[0], '.')
		if dot < 1 {
			return nil, fmt.Errorf("invalid DNF4 package: %s", line)
		}
		packages = append(packages, Package{fields[0][:dot], fields[0][dot+1:], fields[1], fields[2], "rpm"})
	}
	return packages, nil
}
func ParseFlatpak(output, scope string) ([]Package, error) {
	var packages []Package
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 3 || fields[0] == "" || fields[2] == "" {
			return nil, fmt.Errorf("invalid Flatpak output (%s): %s", scope, line)
		}
		ref := strings.Split(fields[0], "/")
		if len(ref) != 4 || (ref[0] != "app" && ref[0] != "runtime") {
			return nil, fmt.Errorf("invalid Flatpak ref: %s", fields[0])
		}
		packages = append(packages, Package{fields[0], ref[2], fields[1], fields[2], scope})
	}
	return packages, nil
}

type Scope struct {
	Name string
	Arg  string
}

func FlatpakScopes(dir string) ([]Scope, error) {
	scopes := []Scope{{"user", "--user"}, {"system", "--system"}}
	files, err := filepath.Glob(filepath.Join(dir, "*.conf"))
	if err != nil {
		return scopes, err
	}
	seen := map[string]bool{"default": true}
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			return scopes, err
		}
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, `[Installation "`) && strings.HasSuffix(line, `"]`) {
				name := strings.TrimSuffix(strings.TrimPrefix(line, `[Installation "`), `"]`)
				if name != "" && !seen[name] {
					scopes = append(scopes, Scope{name, "--installation=" + name})
					seen[name] = true
				}
			}
		}
	}
	return scopes, nil
}
