package updater

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"text/tabwriter"

	"github.com/bautitobal/fedora-update/internal/i18n"
)

func PrintReport(out io.Writer, r Report, l i18n.Locale) {
	fmt.Fprintf(out, "\nfedora-update · %s\n\n", r.System.Name)
	fmt.Fprintln(out, l.Text("repos")+":")
	for _, repo := range r.Repositories {
		fmt.Fprintf(out, "  %s — %s\n", safeText(repo.ID), safeText(repo.Name))
	}
	fmt.Fprintf(out, "\n%s (%d)\n", l.Text("updates"), len(r.Packages))
	if len(r.Packages) > 0 {
		w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, l.Text("columns"))
		for _, p := range r.Packages {
			name := p.Name
			if p.Scope == "rpm" {
				name += "." + p.Arch
			}
			v := p.Version
			if v == "" {
				v = "—"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", safeText(name), safeText(v), safeText(p.Repository), safeText(p.Scope))
		}
		w.Flush()
	} else if len(r.Errors) == 0 {
		fmt.Fprintln(out, l.Text("current"))
	}
	if r.FlatpakMissing {
		fmt.Fprintln(out, l.Text("flatpak_missing"))
	}
	for _, err := range r.Errors {
		fmt.Fprintln(out, "! "+safeText(err))
	}
}

// Package metadata and subprocess errors are untrusted terminal text.
func safeText(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r == 0x9b {
			return ' '
		}
		return r
	}, s)
}
func ReadLine(in io.Reader) string {
	var b strings.Builder
	one := make([]byte, 1)
	for {
		n, err := in.Read(one)
		if n > 0 {
			if one[0] == '\n' {
				break
			}
			if b.Len() < 4096 {
				b.WriteByte(one[0])
			}
		}
		if err != nil {
			break
		}
	}
	return strings.TrimSpace(b.String())
}
func Accepted(s string, l i18n.Locale) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "y" || s == "yes" || (l == "es" && (s == "s" || s == "si" || s == "sí"))
}
func (e *Engine) Update(ctx context.Context, in io.Reader, out, stderr io.Writer, l i18n.Locale) error {
	unlock, err := LockUpdate(ctx, e.Cache, func() { fmt.Fprintln(out, l.Text("waiting_check")) })
	if err != nil {
		if IsBusy(err) {
			return fmt.Errorf("%s (%w)", l.Text("busy"), err)
		}
		return err
	}
	defer func() {
		unlock()
		if err := recordCompletion(e.Cache); err != nil {
			fmt.Fprintln(stderr, l.Text("refresh_failed"), err)
		}
	}()
	fmt.Fprintln(out, l.Text("checking"))
	report := e.Check(ctx)
	if report.DNFNeedsKeyImport {
		PrintReport(out, report, l)
		fmt.Fprintln(out, "\n"+l.Text("key_explanation"))
		fmt.Fprint(out, l.Text("key_prompt"))
		if !Accepted(ReadLine(in), l) {
			fmt.Fprintln(out, l.Text("cancel"))
			return nil
		}
		// Metadata keys belong to the user's per-repository cache. Running this
		// as root would populate a different keyring and leave discovery broken.
		args := append(e.dnfArgs(), "--refresh", "makecache")
		if err := e.Runner.Interactive(ctx, in, out, stderr, e.System.DNF, args...); err != nil {
			return fmt.Errorf("DNF metadata: %w", err)
		}
		fmt.Fprintln(out, l.Text("checking"))
		report = e.Check(ctx)
	}
	PrintReport(out, report, l)
	if len(report.Errors) > 0 {
		return fmt.Errorf("%s", l.Text("partial"))
	}
	if len(report.Packages) == 0 {
		return nil
	}
	fmt.Fprintln(out, "\n"+l.Text("transaction"))
	fmt.Fprint(out, l.Text("prompt"))
	if !Accepted(ReadLine(in), l) {
		fmt.Fprintln(out, l.Text("cancel"))
		return nil
	}
	// Never apply the discovery timeout to package transactions.
	var rpm bool
	scopes := map[string]bool{}
	for _, p := range report.Packages {
		if p.Scope == "rpm" {
			rpm = true
		} else {
			scopes[p.Scope] = true
		}
	}
	if rpm {
		sudo, err := exec.LookPath("sudo")
		if err != nil {
			return fmt.Errorf("sudo: %w", err)
		}
		args := []string{"--", e.System.DNF, "upgrade", "--refresh"}
		if err = e.Runner.Interactive(ctx, in, out, stderr, sudo, args...); err != nil {
			return fmt.Errorf("DNF: %w", err)
		}
	}
	installations, err := FlatpakScopes(e.InstallationsDir)
	if err != nil {
		return err
	}
	for _, scope := range installations {
		if scopes[scope.Name] {
			if err := e.Runner.Interactive(ctx, in, out, stderr, e.FlatpakPath, "update", scope.Arg); err != nil {
				return fmt.Errorf("Flatpak %s: %w", scope.Name, err)
			}
		}
	}
	fmt.Fprintln(out, "\n"+l.Text("done"))
	return nil
}
func IsTerminal() bool { s, e := os.Stdin.Stat(); return e == nil && s.Mode()&os.ModeCharDevice != 0 }
