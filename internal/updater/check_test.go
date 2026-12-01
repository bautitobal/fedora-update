package updater

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/bautitobal/fedora-update/internal/i18n"
)

type call struct {
	name string
	args []string
}
type fakeRunner struct {
	calls       []call
	results     []Result
	interactive []call
	fail        bool
}

func (f *fakeRunner) Capture(_ context.Context, name string, args ...string) Result {
	f.calls = append(f.calls, call{name, args})
	if len(f.results) == 0 {
		return Result{Code: 1, Err: "unexpected command"}
	}
	r := f.results[0]
	f.results = f.results[1:]
	return r
}
func (f *fakeRunner) Interactive(_ context.Context, _ io.Reader, _ io.Writer, _ io.Writer, name string, args ...string) error {
	f.interactive = append(f.interactive, call{name, args})
	if f.fail {
		return errors.New("transaction failed")
	}
	return nil
}

const fixture = `{"Upgrades":[{"name":"kernel-core","arch":"x86_64","evr":"6.19.1-200.fc45","repository":"updates"},{"name":"code","arch":"x86_64","evr":"1.110-1","repository":"vscode"}],"Obsoleting packages":[{"name":"new-name","arch":"noarch","evr":"2-1","repository":"copr:example","obsoletes":[{"name":"old-name","arch":"noarch","evr":"1-1","repository":"@System"}]}]}`

func TestParseDNF5IncludesThirdPartyAndObsoletes(t *testing.T) {
	packages, err := ParseDNF5(fixture)
	if err != nil || len(packages) != 3 {
		t.Fatalf("%+v %v", packages, err)
	}
	for _, p := range packages {
		if p.Name == "old-name" || p.Scope != "rpm" {
			t.Fatal(p)
		}
	}
}
func TestParseDNF5RejectsMalformed(t *testing.T) {
	for _, s := range []string{"", "[]", "null", "warning\n{}", `{"Upgrades":[{"name":"a"}]}`} {
		if _, err := ParseDNF5(s); err == nil {
			t.Fatalf("accepted %q", s)
		}
	}
}
func TestParseDNF5EmptyAndDedup(t *testing.T) {
	p, e := ParseDNF5(`{}`)
	if e != nil || len(p) != 0 {
		t.Fatal(p, e)
	}
	p, e = ParseDNF5(`{"A":[{"name":"a","arch":"noarch","evr":"1","repository":"repo"}],"B":[{"name":"a","arch":"noarch","evr":"1","repository":"other"}]}`)
	if e != nil || len(p) != 1 {
		t.Fatal(p, e)
	}
}
func TestParseDNF4(t *testing.T) {
	p, e := ParseDNF4("\nfoo.bar.x86_64   2.0-1.fc42  rpmfusion-free\n")
	if e != nil || len(p) != 1 || p[0].Name != "foo.bar" || p[0].Arch != "x86_64" {
		t.Fatal(p, e)
	}
	if _, e = ParseDNF4("Could not load repositories"); e == nil {
		t.Fatal("accepted error")
	}
}
func TestFlatpakRefs(t *testing.T) {
	p, e := ParseFlatpak("app/org.example.App/x86_64/stable\t2.0\tflathub\nruntime/org.example.Platform.Locale/x86_64/24.08\t\tflathub\n", "user")
	if e != nil || len(p) != 2 || p[1].Version != "" || p[1].Scope != "user" {
		t.Fatal(p, e)
	}
	if _, e = ParseFlatpak("invalid\t1\tflathub", "user"); e == nil {
		t.Fatal("accepted invalid ref")
	}
}
func TestFlatpakCustomInstallations(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "custom.conf"), []byte("[Installation \"games\"]\nPath=/mnt/games\n[Installation \"default\"]\n[Installation \"games\"]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, e := FlatpakScopes(dir)
	want := []Scope{{"user", "--user"}, {"system", "--system"}, {"games", "--installation=games"}}
	if e != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, e)
	}
}
func engineForTest(t *testing.T, f *fakeRunner) *Engine {
	return &Engine{Runner: f, System: System{Name: "Fedora", DNF: "/usr/bin/dnf5", DNF5: true}, Config: DefaultConfig(), Cache: t.TempDir(), FlatpakPath: "flatpak", InstallationsDir: t.TempDir()}
}
func TestCheckAccepts100AndPreservesScopes(t *testing.T) {
	f := &fakeRunner{results: []Result{{Out: `[{"id":"updates","name":"Updates"}]`}, {Out: fixture, Code: 100}, {Out: "app/org.example.App/x86_64/stable\t2\tflathub\n"}, {Out: "app/org.example.App/x86_64/stable\t2\tflathub\n"}}}
	e := engineForTest(t, f)
	r := e.Check(context.Background())
	if len(r.Errors) != 0 || len(r.Packages) != 5 || len(r.Repositories) != 1 {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(strings.Join(f.calls[1].args, " "), "--refresh check-upgrade --json") {
		t.Fatal(f.calls)
	}
	if f.calls[2].args[1] != "--user" || f.calls[3].args[1] != "--system" {
		t.Fatal(f.calls)
	}
}
func TestCheckPartialFailureNeverMeansCurrent(t *testing.T) {
	f := &fakeRunner{results: []Result{{Out: `[]`}, {Out: `{}`}, {Code: 1, Err: "network offline"}, {Out: ""}}}
	e := engineForTest(t, f)
	r := e.Check(context.Background())
	if len(r.Errors) != 1 {
		t.Fatal(r)
	}
	var out strings.Builder
	PrintReport(&out, r, "en")
	if strings.Contains(out.String(), "system is up to date") {
		t.Fatal(out.String())
	}
}
func TestCheckMissingFlatpakAndBadDNF(t *testing.T) {
	f := &fakeRunner{results: []Result{{Out: `[]`}, {Out: "broken"}}}
	e := engineForTest(t, f)
	e.FlatpakPath = ""
	r := e.Check(context.Background())
	if !r.FlatpakMissing || len(r.Errors) != 1 {
		t.Fatal(r)
	}
}
func TestUpdateDeclineAndPartialDoNotApply(t *testing.T) {
	for _, test := range []struct {
		answer string
		bad    bool
	}{{"n\n", false}, {"\n", false}, {"y\n", true}} {
		t.Run(test.answer, func(t *testing.T) {
			result := Result{Out: fixture, Code: 100}
			if test.bad {
				result = Result{Code: 1, Err: "offline"}
			}
			f := &fakeRunner{results: []Result{{Out: `[]`}, result}}
			e := engineForTest(t, f)
			e.Config.Flatpak = false
			err := e.Update(context.Background(), strings.NewReader(test.answer), io.Discard, io.Discard, "en")
			if test.bad && err == nil {
				t.Fatal("partial check accepted")
			}
			if len(f.interactive) != 0 {
				t.Fatal(f.interactive)
			}
		})
	}
}
func TestUpdateRequiresConfirmationAndNoAutomaticYes(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "sudo"), []byte("#!/bin/sh\nexit 99\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	f := &fakeRunner{results: []Result{{Out: `[]`}, {Out: fixture, Code: 100}, {Out: "app/org.example.App/x86_64/stable\t2\tflathub\n"}, {Out: ""}, {Out: "running"}, {Code: 1}}}
	e := engineForTest(t, f)
	if err := e.Update(context.Background(), strings.NewReader("sí\n"), io.Discard, io.Discard, "es"); err != nil {
		t.Fatal(err)
	}
	if len(f.interactive) != 2 {
		t.Fatal(f.interactive)
	}
	if got := strings.Join(f.interactive[0].args, " "); got != "-- /usr/bin/dnf5 upgrade --refresh" {
		t.Fatal(got)
	}
	if got := strings.Join(f.interactive[1].args, " "); got != "update --user" {
		t.Fatal(got)
	}
}
func TestDNFFailureStopsFollowingTransactions(t *testing.T) {
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "sudo"), []byte("#!/bin/sh\n"), 0700)
	t.Setenv("PATH", bin)
	f := &fakeRunner{fail: true, results: []Result{{Out: `[]`}, {Out: fixture}, {Out: "app/org.example.App/x86_64/stable\t2\tflathub\n"}, {Out: ""}}}
	e := engineForTest(t, f)
	if err := e.Update(context.Background(), strings.NewReader("y\n"), io.Discard, io.Discard, "en"); err == nil {
		t.Fatal("missing failure")
	}
	if len(f.interactive) != 1 {
		t.Fatal(f.interactive)
	}
}
func TestLockExclusionAndStaleFile(t *testing.T) {
	dir := t.TempDir()
	release, e := Lock(dir, true)
	if e != nil {
		t.Fatal(e)
	}
	if unlock, e := Lock(dir, false); e == nil {
		unlock()
		t.Fatal("shared lock allowed during update")
	}
	release()
	release, e = Lock(dir, false)
	if e != nil {
		t.Fatal(e)
	}
	defer release()
	if unlock, e := Lock(dir, false); e != nil {
		t.Fatal(e)
	} else {
		unlock()
	}
	if unlock, e := Lock(dir, true); e == nil {
		unlock()
		t.Fatal("exclusive lock allowed during check")
	}
}
func TestConfirmation(t *testing.T) {
	for _, v := range []string{"s", "sí", "SI", " y ", "yes"} {
		if !Accepted(v, i18n.Locale("es")) {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"", "n", "sure", "s"} {
		if Accepted(v, "en") {
			t.Fatal(v)
		}
	}
}
func TestSafeTerminalOutput(t *testing.T) {
	if strings.ContainsAny(safeText("foo\x1b[2J\nbar"), "\x1b\n") {
		t.Fatal("control characters survived")
	}
}
func TestOSRelease(t *testing.T) {
	r := ParseOSRelease("ID=fedora\nVERSION_ID=45\nPRETTY_NAME=\"Fedora Linux 45\"\n")
	if r["ID"] != "fedora" || r["PRETTY_NAME"] != "Fedora Linux 45" {
		t.Fatal(r)
	}
}
func TestMachineEnvClearsInheritedLocale(t *testing.T) {
	t.Setenv("LC_ALL", "es_AR.UTF-8")
	t.Setenv("LANGUAGE", "es")
	for _, v := range machineEnv() {
		if v == "LC_ALL=es_AR.UTF-8" || v == "LANGUAGE=es" {
			t.Fatal(v)
		}
	}
}
func TestConfigValidation(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	for _, s := range []string{`{"interval":"0s"}`, `{"timeout":"broken"}`, `{"language":"xyz"}`, `{"terminal":[""]}`} {
		os.WriteFile(p, []byte(s), 0600)
		if _, err := LoadConfig(p); err == nil {
			t.Fatal(s)
		}
	}
	os.WriteFile(p, []byte(`{"language":"es","flatpak":false}`), 0600)
	c, e := LoadConfig(p)
	if e != nil || c.Interval != "1h" || c.Flatpak {
		t.Fatal(c, e)
	}
}

const keyError = "Importing OpenPGP key 0x5A278D9C:\n UserID: Test repository\n Fingerprint: TEST\nIs this ok [y/N]: Failed to download metadata: Signing key not found"

const missingMetadataKeyError = `Failed to download metadata (baseurl: "https://paulcarroty.gitlab.io/vscodium-deb-rpm-repo/rpms/") for repository "dotfiles-vscodium": repomd.xml GPG signature verification error: Signing key not found`

func TestCheckRecognizesMissingMetadataKeyWithoutImportPrompt(t *testing.T) {
	for _, result := range []Result{{Code: 1, Err: missingMetadataKeyError}, {Code: 1, Out: missingMetadataKeyError}} {
		f := &fakeRunner{results: []Result{{Out: `[]`}, result}}
		e := engineForTest(t, f)
		e.Config.Flatpak = false
		r := e.Check(context.Background())
		if !r.DNFNeedsKeyImport || len(r.Errors) != 1 {
			t.Fatalf("missing metadata key was not recognized: %+v", r)
		}
	}
}

func TestCheckDeclinesKeyImports(t *testing.T) {
	f := &fakeRunner{results: []Result{{Out: `[]`}, {Code: 1, Err: keyError}}}
	e := engineForTest(t, f)
	e.Config.Flatpak = false
	r := e.Check(context.Background())
	if !r.DNFNeedsKeyImport || len(r.Errors) != 1 {
		t.Fatalf("%+v", r)
	}
	for _, c := range f.calls {
		if !strings.Contains(strings.Join(c.args, " "), "--assumeno") {
			t.Fatal(c)
		}
	}
}
func TestSignatureFailureDoesNotOfferKeyImport(t *testing.T) {
	f := &fakeRunner{results: []Result{{Out: `[]`}, {Code: 1, Err: "repomd.xml signature is invalid"}}}
	e := engineForTest(t, f)
	e.Config.Flatpak = false
	if r := e.Check(context.Background()); r.DNFNeedsKeyImport || len(r.Errors) != 1 {
		t.Fatalf("%+v", r)
	}
}
func TestKeyApprovalRechecksSameUserCacheBeforeUpdating(t *testing.T) {
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "sudo"), []byte("#!/bin/sh\n"), 0700)
	t.Setenv("PATH", bin)
	f := &fakeRunner{results: []Result{{Out: `[]`}, {Code: 1, Err: missingMetadataKeyError}, {Out: `[]`}, {Out: fixture, Code: 100}}}
	e := engineForTest(t, f)
	e.Config.Flatpak = false
	if err := e.Update(context.Background(), strings.NewReader("y\ny\n"), io.Discard, io.Discard, "en"); err != nil {
		t.Fatal(err)
	}
	if len(f.interactive) != 2 {
		t.Fatal(f.interactive)
	}
	first := f.interactive[0]
	if first.name != e.System.DNF {
		t.Fatalf("metadata refresh must run as the user: %+v", first)
	}
	joined := strings.Join(first.args, " ")
	if !strings.Contains(joined, "--setopt=cachedir="+filepath.Join(e.Cache, "dnf", "cache")) || !strings.HasSuffix(joined, "--refresh makecache") {
		t.Fatal(first)
	}
	for _, forbidden := range []string{"--assumeno", "--assumeyes", "--nogpgcheck", "repo_gpgcheck=0", "gpgcheck=0"} {
		if strings.Contains(joined, forbidden) {
			t.Fatal(joined)
		}
	}
	if !strings.Contains(strings.Join(f.interactive[1].args, " "), "upgrade --refresh") {
		t.Fatal(f.interactive)
	}
}
func TestKeyApprovalCanBeDeclined(t *testing.T) {
	f := &fakeRunner{results: []Result{{Out: `[]`}, {Code: 1, Err: keyError}}}
	e := engineForTest(t, f)
	e.Config.Flatpak = false
	if err := e.Update(context.Background(), strings.NewReader("n\n"), io.Discard, io.Discard, "en"); err != nil {
		t.Fatal(err)
	}
	if len(f.interactive) != 0 {
		t.Fatal(f.interactive)
	}
}
func TestKeyRefreshFailureStopsUpdates(t *testing.T) {
	f := &fakeRunner{fail: true, results: []Result{{Out: `[]`}, {Code: 1, Err: keyError}}}
	e := engineForTest(t, f)
	e.Config.Flatpak = false
	if err := e.Update(context.Background(), strings.NewReader("y\n"), io.Discard, io.Discard, "en"); err == nil {
		t.Fatal("metadata failure accepted")
	}
	if len(f.interactive) != 1 || !strings.Contains(strings.Join(f.interactive[0].args, " "), "makecache") {
		t.Fatal(f.interactive)
	}
}
