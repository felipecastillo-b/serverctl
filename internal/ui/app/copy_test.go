package app

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/felipecastillo-b/serverctl/internal/config"
	"github.com/felipecastillo-b/serverctl/internal/demo"
	"github.com/felipecastillo-b/serverctl/internal/ui/screens"
)

// TestDetailCopyUsesInjectedCopier proves the shell hands its copier to the
// details it pushes, so tests and demo never touch the real clipboard, and
// that an injected copier wins over a configured local fallback.
func TestDetailCopyUsesInjectedCopier(t *testing.T) {
	var got string
	src := demo.Sources()
	src.Copy = func(text string) { got = text }
	cfg := config.Default()
	cfg.ClipboardFallback = config.ClipboardFallbackAuto
	m := NewWithOptions(cfg, Options{
		Sources:  src,
		Identity: demo.Identity,
		Audit:    demo.NoopAudit,
		Demo:     true,
	})
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m, _ = send(t, m, screens.OpenDetailMsg{
		Title: "Log entry · sshd.service",
		Lines: []string{"Unit:  sshd.service", "Priority: 4 warning"},
	})
	if len(m.stack) == 0 {
		t.Fatal("open detail must push a screen")
	}

	m, cmd := send(t, m, runesKey("y"))
	if cmd == nil {
		t.Fatal("y on a detail must arm the copy feedback timer")
	}
	if !strings.Contains(got, "Log entry · sshd.service") ||
		!strings.Contains(got, "Priority: 4 warning") {
		t.Errorf("copied text = %q", got)
	}
	if view := m.View(); !strings.Contains(view, "copied") {
		t.Errorf("the detail must show copy feedback:\n%s", view)
	}
}
