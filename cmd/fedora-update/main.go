package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/bautitobal/fedora-update/internal/desktop"
	"github.com/bautitobal/fedora-update/internal/i18n"
	"github.com/bautitobal/fedora-update/internal/tray"
	"github.com/bautitobal/fedora-update/internal/updater"
)

var version = "0.1.0"

const usage = `fedora-update — bautitobal

Usage: fedora-update [--config PATH] COMMAND [OPTIONS]

Commands:
  tray            Start the tray applet (default)
  open            Open the interactive updater in a terminal
  check [--json]  List updates without installing anything
  update [--hold] List updates and ask before applying them
  version         Show version and author

Configuration: ~/.config/fedora-update/config.json
Check exit codes: 0 = no updates, 100 = updates available, 1 = error.
Languages: español / English (system locale).
`

func main() { os.Exit(run(os.Args[1:])) }
func run(args []string) int {
	flags := flag.NewFlagSet("fedora-update", flag.ContinueOnError)
	path := flags.String("config", updater.ConfigPath(), "configuration file")
	showVersion := flags.Bool("version", false, "show version")
	flags.Usage = func() { fmt.Fprint(flags.Output(), usage) }
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 1
	}
	if *showVersion {
		return printVersion()
	}
	rest := flags.Args()
	command := "tray"
	if len(rest) > 0 {
		command = rest[0]
		rest = rest[1:]
	}
	if command == "version" {
		return printVersion()
	}
	if command == "help" {
		fmt.Print(usage)
		return 0
	}
	if command == "icon" {
		attention := len(rest) == 1 && rest[0] == "--updates"
		if err := tray.WriteIcon(os.Stdout, attention); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	sub := flag.NewFlagSet(command, flag.ContinueOnError)
	var jsonOutput, hold bool
	switch command {
	case "check":
		sub.BoolVar(&jsonOutput, "json", false, "JSON report")
	case "update":
		sub.BoolVar(&hold, "hold", false, "wait before closing")
	case "tray", "open":
	default:
		fmt.Fprint(os.Stderr, usage)
		return 1
	}
	if err := sub.Parse(rest); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 1
	}
	if sub.NArg() != 0 {
		fmt.Fprint(os.Stderr, usage)
		return 1
	}
	config, err := updater.LoadConfig(*path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	locale := i18n.Detect(config.Language)
	finish := func(code int) int {
		if hold {
			fmt.Fprintln(os.Stdout, locale.Text("press"))
			updater.ReadLine(os.Stdin)
		}
		return code
	}
	if os.Geteuid() == 0 {
		fmt.Fprintln(os.Stderr, locale.Text("root"))
		return finish(1)
	}
	if command == "open" {
		binary, err := os.Executable()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		cmd, err := desktop.Terminal(config.Terminal, binary, "--config", *path, "update", "--hold")
		if err != nil {
			fmt.Fprintln(os.Stderr, locale.Text("terminal"), err)
			return 1
		}
		cmd.Stderr = os.Stderr
		if err = cmd.Run(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	system, err := updater.DetectSystem()
	if err != nil {
		fmt.Fprintln(os.Stderr, locale.Text("unsupported"), err)
		return finish(1)
	}
	engine := updater.NewEngine(system, config)
	if command == "update" {
		if !updater.IsTerminal() {
			fmt.Fprintln(os.Stderr, "Use fedora-update open, or run update in an interactive terminal.")
			return finish(1)
		}
		// Keep default terminal signal handling for interactive package managers.
		if err := engine.Update(context.Background(), os.Stdin, os.Stdout, os.Stderr, locale); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return finish(1)
		}
		return finish(0)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if command == "tray" {
		if err := tray.Run(ctx, engine, locale, *path); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	unlock, err := updater.Lock(engine.Cache, false)
	if err != nil {
		fmt.Fprintln(os.Stderr, locale.Text("busy"), err)
		return 1
	}
	defer unlock()
	report := engine.Check(ctx)
	if jsonOutput {
		err = json.NewEncoder(os.Stdout).Encode(report)
	} else {
		updater.PrintReport(os.Stdout, report, locale)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if len(report.Errors) > 0 {
		return 1
	}
	if len(report.Packages) > 0 {
		return 100
	}
	return 0
}
func printVersion() int { fmt.Printf("fedora-update %s\nAuthor: bautitobal\n", version); return 0 }
