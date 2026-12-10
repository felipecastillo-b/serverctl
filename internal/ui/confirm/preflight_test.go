package confirm

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// TestDetailAndCopy pins the advisory preflight variant: the modal can carry
// extra lines, custom button labels and a copy action without resolving the
// decision.
func TestDetailAndCopy(t *testing.T) {
	m := New("Restart unit nginx.service?", theme.Dark())
	m.SetDetail([]string{
		"polkit requires interactive authentication.",
		"Equivalent command:",
		"sudo systemctl restart nginx.service",
	})
	m.SetLabels("try anyway", "cancel")
	var copied string
	m.SetCopy("sudo systemctl restart nginx.service", func(text string) {
		copied = text
	})

	out := m.View(80, 24)
	for _, want := range []string{
		"polkit requires interactive authentication.",
		"Equivalent command:",
		"sudo systemctl restart nginx.service",
		"try anyway",
		"cancel",
		"copy",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("modal view missing %q:\n%s", want, out)
		}
	}

	m.UpdateKey(key("c"))
	if copied != "sudo systemctl restart nginx.service" {
		t.Errorf("copy callback = %q, want the command", copied)
	}
	if m.Decision() != Pending {
		t.Errorf("copy resolved the modal: %v", m.Decision())
	}
	if !strings.Contains(m.View(80, 24), "copied") {
		t.Errorf("copy feedback missing from the modal")
	}
}

// TestMouseButtonsWithDetail keeps the render/hit-test contract intact when
// the modal grows extra lines.
func TestMouseButtonsWithDetail(t *testing.T) {
	tests := []struct {
		name string
		want Decision
	}{
		{"yes button", Confirmed},
		{"no button", Denied},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := New("Confirm?", theme.Dark())
			m.SetDetail([]string{"a reason", "a command"})
			m.SetLabels("try anyway", "cancel")
			m.View(80, 24)
			yes, no := m.buttonRects()
			target := yes
			if tt.want == Denied {
				target = no
			}
			x, y := (target.x0+target.x1)/2, target.y0
			m.UpdateMouse(tea.MouseMsg(tea.MouseEvent{
				Action: tea.MouseActionPress,
				Button: tea.MouseButtonLeft,
				X:      x, Y: y,
			}))
			if m.Decision() != tt.want {
				t.Errorf("click on %s center = %v, want %v", tt.name, m.Decision(), tt.want)
			}
		})
	}
}

// TestResetClearsPreflight pins that a reused modal never leaks the previous
// warning, labels or copy target.
func TestResetClearsPreflight(t *testing.T) {
	m := New("first?", theme.Dark())
	m.SetDetail([]string{"old detail"})
	m.SetLabels("old yes", "old no")
	m.SetCopy("old command", func(string) {})
	m.Reset("second?")

	out := m.View(80, 24)
	for _, unwanted := range []string{"old detail", "old yes", "old no", "old command", "copy"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("reset modal still renders %q:\n%s", unwanted, out)
		}
	}
	m.UpdateKey(key("c"))
	if m.Decision() != Pending {
		t.Errorf("copy without a target resolved the modal: %v", m.Decision())
	}
}

// TestCopyWithoutTargetIsInert ensures the c key never panics or resolves an
// ordinary confirmation.
func TestCopyWithoutTargetIsInert(t *testing.T) {
	m := New("Confirm?", theme.Dark())
	m.UpdateKey(key("c"))
	if m.Decision() != Pending {
		t.Errorf("c without a copy target = %v, want Pending", m.Decision())
	}
}
