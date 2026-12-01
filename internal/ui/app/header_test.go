package app

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/felipecastillo-b/serverctl/internal/collectors"
	"github.com/felipecastillo-b/serverctl/internal/config"
	"github.com/felipecastillo-b/serverctl/internal/ui/screens"
)

// TestComposeIdentity pins the degradation order of the header label: both
// parts join as user@host, a missing part leaves the other one, and an empty
// identity keeps the pre-P2 header untouched.
func TestComposeIdentity(t *testing.T) {
	tests := []struct {
		name        string
		login, host string
		want        string
	}{
		{"user and host", "tester", "buildbox", "tester@buildbox"},
		{"host without user", "", "buildbox", "buildbox"},
		{"user without host", "tester", "", "tester"},
		{"neither part", "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := composeIdentity(tt.login, tt.host); got != tt.want {
				t.Errorf("composeIdentity(%q, %q) = %q, want %q",
					tt.login, tt.host, got, tt.want)
			}
		})
	}
}

// TestHeaderIdentityUsesUserAndCollectorHost wires the two sources together:
// $USER from the login environment and the hostname the collector reads from
// the fixture root.
func TestHeaderIdentityUsesUserAndCollectorHost(t *testing.T) {
	t.Setenv("USER", "tester")
	sys := collectors.New(filepath.Join("..", "..", "collectors", "testdata"))

	if got, want := headerIdentity(sys), "tester@buildbox"; got != want {
		t.Errorf("headerIdentity() = %q, want %q", got, want)
	}
}

// TestHeaderIdentityDegradesWithoutHost keeps the label honest when the
// hostname cannot be read: the user alone, never a dangling "@".
func TestHeaderIdentityDegradesWithoutHost(t *testing.T) {
	t.Setenv("USER", "tester")
	sys := collectors.New(t.TempDir())

	if got, want := headerIdentity(sys), "tester"; got != want {
		t.Errorf("headerIdentity() = %q, want %q", got, want)
	}
}

// TestNewWithSystemWiresTheHeaderIdentity proves the constructor resolves the
// header label, not only the helper.
func TestNewWithSystemWiresTheHeaderIdentity(t *testing.T) {
	t.Setenv("USER", "tester")
	sys := collectors.New(filepath.Join("..", "..", "collectors", "testdata"))

	m := NewWithSystem(config.Default(), sys)
	if got, want := m.identity, "tester@buildbox"; got != want {
		t.Errorf("Model.identity = %q, want %q", got, want)
	}
}

// TestHeaderShowsIdentityRightAligned freezes the header contract: the title
// stays on the left, the identity ends the bar, and every render is exactly
// the terminal width.
func TestHeaderShowsIdentityRightAligned(t *testing.T) {
	m, _ := send(t, New(config.Default()), tea.WindowSizeMsg{Width: 100, Height: 30})
	m.identity = "tester@buildbox"

	view := m.headerView()
	if got := lipgloss.Width(view); got != 100 {
		t.Fatalf("header width = %d, want 100", got)
	}
	plain := ansi.Strip(view)
	if !strings.Contains(plain, "serverctl › Dashboard") {
		t.Errorf("header lost the program and screen title: %q", plain)
	}
	if !strings.HasSuffix(plain, "tester@buildbox ") {
		t.Errorf("header must right-align the identity: %q", plain)
	}
}

// TestHeaderDropsIdentityBeforeClippingTitle pins the priority rule: a narrow
// bar keeps the screen title and drops the identity whole instead of letting
// the identity squeeze or clip the title.
func TestHeaderDropsIdentityBeforeClippingTitle(t *testing.T) {
	m, _ := send(t, New(config.Default()), tea.WindowSizeMsg{Width: 40, Height: 30})
	m.identity = "verylonguser@verylonghost"

	view := m.headerView()
	if got := lipgloss.Width(view); got != 40 {
		t.Fatalf("header width = %d, want 40", got)
	}
	plain := ansi.Strip(view)
	if strings.Contains(plain, "verylong") {
		t.Errorf("header kept an identity that does not fit: %q", plain)
	}
	if !strings.Contains(plain, "serverctl › Dashboard") {
		t.Errorf("header lost the title to the identity: %q", plain)
	}
}

// TestHeaderTruncatesLongTitles keeps the bar inside the terminal when the
// screen title alone is wider than the pane, e.g. a long unit detail.
func TestHeaderTruncatesLongTitles(t *testing.T) {
	m, _ := send(t, New(config.Default()), tea.WindowSizeMsg{Width: 40, Height: 30})
	m.identity = "tester@buildbox"
	m, _ = send(t, m, screens.OpenDetailMsg{Title: strings.Repeat("x", 80)})

	view := m.headerView()
	if got := lipgloss.Width(view); got != 40 {
		t.Fatalf("header width = %d, want 40", got)
	}
	plain := ansi.Strip(view)
	if !strings.HasPrefix(plain, " serverctl › ") {
		t.Errorf("header lost its prefix while truncating: %q", plain)
	}
	if !strings.Contains(plain, "…") {
		t.Errorf("header must mark a truncated title: %q", plain)
	}
}

// TestHeaderWithoutIdentityRendersTitle preserves the pre-P2 rendering when
// neither the user nor the hostname is available.
func TestHeaderWithoutIdentityRendersTitle(t *testing.T) {
	m, _ := send(t, New(config.Default()), tea.WindowSizeMsg{Width: 80, Height: 30})
	m.identity = ""

	view := m.headerView()
	if got := lipgloss.Width(view); got != 80 {
		t.Fatalf("header width = %d, want 80", got)
	}
	plain := ansi.Strip(view)
	if got, want := strings.TrimRight(plain, " "), " serverctl › Dashboard"; got != want {
		t.Errorf("header = %q, want %q", got, want)
	}
}
