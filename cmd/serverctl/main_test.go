package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/felipecastillo-b/serverctl/internal/doctor"
)

// writeConfig writes body to a config.yaml under the test's temp directory
// and returns its path.
func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

// TestRunRejectsInvalidConfig covers every rejection path that returns
// before the TUI starts. A valid config is deliberately absent: run would
// launch Bubble Tea and block until the test harness kills it.
// TestRunModeDemoStillValidatesConfig proves --demo does not bypass config
// validation: demo only swaps the data sources after a valid config.
func TestRunModeDemoStillValidatesConfig(t *testing.T) {
	err := runMode(writeConfig(t, "theme: nope\n"), true)
	if err == nil {
		t.Fatal("runMode(demo) with an invalid theme returned nil")
	}
	if !strings.Contains(err.Error(), "theme must be") {
		t.Errorf("error %q does not contain %q", err, "theme must be")
	}
}

func TestRunRejectsInvalidConfig(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "unknown theme",
			body: "theme: nope\n",
			want: "theme must be",
		},
		{
			name: "refresh below one",
			body: "refresh_seconds: -1\n",
			want: "refresh_seconds must be at least 1",
		},
		{
			name: "interval below one",
			body: "intervals: {logs: 0}\n",
			want: "intervals.logs must be at least 1",
		},
		{
			name: "unknown global action",
			body: "keys: {nope: x}\n",
			want: "invalid keybinding override",
		},
		{
			name: "unknown screen",
			body: "screen_keys: {nope: {kill: x}}\n",
			want: "invalid screen keybinding override",
		},
		{
			name: "unknown screen action",
			body: "screen_keys: {processes: {nope: x}}\n",
			want: "invalid screen keybinding override",
		},
		{
			name: "empty screen key",
			body: "screen_keys: {processes: {kill: \"\"}}\n",
			want: "empty key",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := run(writeConfig(t, tt.body))
			if err == nil {
				t.Fatalf("run with %s config returned nil error", tt.name)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not contain %q", err, tt.want)
			}
		})
	}
}

func TestRunCLIDoctorDispatches(t *testing.T) {
	var gotArgs []string
	var out, errOut bytes.Buffer

	code := runCLIWith([]string{"doctor", "--config", "x"}, &out, &errOut,
		func(args []string, stdout, stderr io.Writer) int {
			gotArgs = append([]string(nil), args...)
			_, _ = io.WriteString(stdout, "fake doctor")
			return 0
		})

	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if !slices.Equal(gotArgs, []string{"--config", "x"}) {
		t.Errorf("doctor args = %v, want [--config x]", gotArgs)
	}
	if got, want := out.String(), "fake doctor"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

func TestRunCLIDoctorExitCode(t *testing.T) {
	code := runCLIWith([]string{"doctor"}, io.Discard, io.Discard,
		func([]string, io.Writer, io.Writer) int { return 1 })
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
}

func TestRunDoctorRejectsUnexpectedArgument(t *testing.T) {
	code := runDoctorWith([]string{"extra"}, io.Discard, io.Discard,
		func(doctor.Options) []doctor.Check {
			t.Fatal("checks ran despite the unexpected argument")
			return nil
		})
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
}

func TestRunDoctorFailExitCode(t *testing.T) {
	var out bytes.Buffer
	checks := []doctor.Check{{Name: "fake", Run: func(context.Context) doctor.Result {
		return doctor.Result{Status: doctor.Fail, Detail: "boom", Fix: "fix it"}
	}}}

	code := runDoctorWith(nil, &out, io.Discard, func(doctor.Options) []doctor.Check {
		return checks
	})

	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(out.String(), "FAIL") {
		t.Errorf("stdout %q does not contain FAIL", out.String())
	}
	if !strings.Contains(out.String(), "fix: fix it") {
		t.Errorf("stdout %q does not contain the fix", out.String())
	}
}

func TestRunTUIPrintsVersion(t *testing.T) {
	var out, errOut bytes.Buffer
	code := runTUI([]string{"--version"}, &out, &errOut)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	want := fmt.Sprintf("serverctl %s (commit %s, built %s, %s)\n",
		version, commit, buildDate, runtime.Version())
	if got := out.String(); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

// TestRunTUIVersionRendersInjectedIdentity sets distinct values so the test
// fails if --version ever stops reading one of the ldflags fields.
func TestRunTUIVersionRendersInjectedIdentity(t *testing.T) {
	oldVersion, oldCommit, oldBuildDate := version, commit, buildDate
	t.Cleanup(func() { version, commit, buildDate = oldVersion, oldCommit, oldBuildDate })
	version, commit, buildDate = "v9.9.9", "abc1234", "2026-12-09T04:12:37Z"

	var out, errOut bytes.Buffer
	if code := runTUI([]string{"--version"}, &out, &errOut); code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, errOut.String())
	}
	want := fmt.Sprintf("serverctl v9.9.9 (commit abc1234, built 2026-12-09T04:12:37Z, %s)\n",
		runtime.Version())
	if got := out.String(); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

func TestRunTUIRejectsUnknownFlag(t *testing.T) {
	if code := runTUI([]string{"--nope"}, io.Discard, io.Discard); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
}

func TestRunTUIHelpExitsZero(t *testing.T) {
	if code := runTUI([]string{"--help"}, io.Discard, io.Discard); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
}
