package theme_test

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// envWithout returns the current environment with the named variables
// removed, so the helper process's color detection depends only on the
// variables the test sets.
func envWithout(names ...string) []string {
	blocked := make(map[string]bool, len(names))
	for _, name := range names {
		blocked[name] = true
	}
	env := make([]string, 0, len(os.Environ()))
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if !blocked[name] {
			env = append(env, entry)
		}
	}
	return env
}

// TestNoColorHonored pins the renderer behavior serverctl starts from: with
// NO_COLOR set, lipgloss's default profile is plain, so a color-only style
// emits no ANSI styling at all. The app then forces ANSI and uses
// theme.Mono so non-color attributes (reverse, bold) survive; see the mono
// tests in the app, screens, palette and sidebar packages. CLICOLOR_FORCE
// alone is the positive control, because the test environment is not a TTY
// and lipgloss stays plain regardless.
func TestNoColorHonored(t *testing.T) {
	plain := runColorHelper(t, "NO_COLOR=1", "CLICOLOR_FORCE=1")
	if strings.Contains(plain, "\x1b[") {
		t.Errorf("NO_COLOR must strip ANSI styling, got %q", plain)
	}
	styled := runColorHelper(t, "CLICOLOR_FORCE=1")
	if !strings.Contains(styled, "\x1b[") {
		t.Fatalf("without NO_COLOR, CLICOLOR_FORCE must style output, got %q", styled)
	}
}

// runColorHelper renders one styled string in a fresh process with the
// given environment so the lazily detected color profile sees it.
func runColorHelper(t *testing.T, env ...string) string {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=TestNoColorHelperProcess")
	cmd.Env = append(envWithout("NO_COLOR", "CLICOLOR", "CLICOLOR_FORCE"), env...)
	cmd.Env = append(cmd.Env, "GO_WANT_NO_COLOR_HELPER=1")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("helper process: %v", err)
	}
	return string(out)
}

// TestNoColorHelperProcess is the subprocess target, not a test: it prints
// one bold red string through lipgloss and exits before the test framework
// reports anything else.
func TestNoColorHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_NO_COLOR_HELPER") != "1" {
		return
	}
	_, _ = fmt.Print(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#ff0000")).Render("styled"))
	os.Exit(0)
}
