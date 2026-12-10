// Command serverctl is a local-first, single-binary TUI for Linux server
// administration and monitoring over SSH.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/felipecastillo-b/serverctl/internal/config"
	"github.com/felipecastillo-b/serverctl/internal/doctor"
	"github.com/felipecastillo-b/serverctl/internal/ui/app"
	"github.com/felipecastillo-b/serverctl/internal/ui/keys"
	"github.com/felipecastillo-b/serverctl/internal/ui/screens"
)

// Build identity, injected via -ldflags by the Makefile and goreleaser. A
// plain `go build` keeps the defaults so --version still works.
var (
	version   = "dev"
	commit    = "none"
	buildDate = "unknown"
)

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr))
}

// runCLI dispatches the doctor subcommand and otherwise starts the TUI.
// `serverctl doctor` must never fall through to the TUI: a user typing it
// expects diagnostics, not the alternate screen.
func runCLI(args []string, stdout, stderr io.Writer) int {
	return runCLIWith(args, stdout, stderr, runDoctor)
}

// runCLIWith is the test seam for the subcommand dispatch. doctorFn replaces
// the real doctor run so main tests never depend on the host's systemd,
// journal or container sockets.
func runCLIWith(args []string, stdout, stderr io.Writer,
	doctorFn func([]string, io.Writer, io.Writer) int) int {
	if len(args) > 0 && args[0] == "doctor" {
		return doctorFn(args[1:], stdout, stderr)
	}
	return runTUI(args, stdout, stderr)
}

// runTUI parses the flat flags, prints --version and starts the live TUI.
func runTUI(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("serverctl", flag.ContinueOnError)
	fs.SetOutput(stderr)
	showVersion := fs.Bool("version", false, "print version and exit")
	configPath := fs.String("config", config.Path(), "path to the YAML config file")
	demoMode := fs.Bool("demo", false, "render deterministic demo data; never reads or changes the system")
	fs.Usage = func() {
		// Best-effort usage print: there is no useful recovery if writing
		// to stderr fails, but errcheck still requires an explicit decision.
		if _, err := fmt.Fprintf(fs.Output(),
			"serverctl - local-first TUI for Linux server administration over SSH\n\n"+
				"Usage: serverctl [flags]\n"+
				"       serverctl doctor [--config path]\n\n"); err != nil {
			return
		}
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if *showVersion {
		_, _ = fmt.Fprintf(stdout, "serverctl %s (commit %s, built %s, %s)\n",
			version, commit, buildDate, runtime.Version())
		return 0
	}

	if err := runMode(*configPath, *demoMode); err != nil {
		// Best-effort report: if stderr itself fails, the non-zero exit
		// code is the only signal left.
		_, _ = fmt.Fprintf(stderr, "serverctl: %v\n", err)
		return 1
	}
	return 0
}

// runDoctor parses the doctor flags and runs the real diagnostics.
func runDoctor(args []string, stdout, stderr io.Writer) int {
	return runDoctorWith(args, stdout, stderr, doctor.DefaultChecks)
}

// runDoctorWith is the test seam for the checks: main tests inject a fixed
// report instead of probing the host running the tests.
func runDoctorWith(args []string, stdout, stderr io.Writer,
	checks func(doctor.Options) []doctor.Check) int {
	fs := flag.NewFlagSet("serverctl doctor", flag.ContinueOnError)
	fs.SetOutput(stderr)
	configPath := fs.String("config", config.Path(), "path to the YAML config file")
	fs.Usage = func() {
		if _, err := fmt.Fprintf(fs.Output(),
			"Usage: serverctl doctor [--config path]\n\n"+
				"Read-only first-run diagnostics; no changes are made.\n\n"); err != nil {
			return
		}
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		_, _ = fmt.Fprintf(stderr, "serverctl doctor: unexpected argument %q\n", fs.Arg(0))
		return 2
	}

	report := doctor.Run(context.Background(), version, checks(doctor.Options{
		Version:        version,
		ConfigPath:     *configPath,
		ValidateConfig: validateConfig,
	}))
	_, _ = fmt.Fprint(stdout, report.Render())
	return report.ExitCode()
}

// run loads the configuration, validates the key overrides before entering
// the alternate screen, and starts the live TUI. A missing config file is not
// an error: config.Load falls back to the defaults.
func run(configPath string) error {
	return runMode(configPath, false)
}

// runMode is run with the demo switch: demo mode swaps the live sources for
// deterministic fixtures without changing config validation or the TUI.
func runMode(configPath string, demo bool) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	if err := validateConfig(cfg); err != nil {
		return err
	}

	// NO_COLOR asks for no color, not for no styling: force a color-capable
	// profile so the mono palette's reverse-video cues survive the terminal
	// renderer's plain profile. Theme.Mono keeps every color role empty.
	mono := termenv.EnvNoColor()
	if mono {
		lipgloss.SetColorProfile(termenv.ANSI)
	}
	var model app.Model
	if demo {
		model = app.NewWithOptions(cfg, app.DemoOptions(mono))
	} else {
		model = app.NewWithOptions(cfg, app.LiveOptions(mono))
	}
	program := tea.NewProgram(model, tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := program.Run(); err != nil {
		return fmt.Errorf("run TUI: %w", err)
	}
	return nil
}

// validateConfig applies the key overrides before the alternate screen so the
// TUI never starts with a config it cannot honor. The doctor reuses this
// function, keeping its verdict identical to the startup failure the user
// would hit.
func validateConfig(cfg config.Config) error {
	global := keys.DefaultGlobal()
	if err := global.ApplyOverrides(cfg.Keys); err != nil {
		return fmt.Errorf("invalid keybinding override: %w", err)
	}
	if err := screens.ValidateScreenKeys(cfg.ScreenKeys); err != nil {
		return fmt.Errorf("invalid screen keybinding override: %w", err)
	}
	return nil
}
