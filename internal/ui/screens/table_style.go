package screens

import (
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"

	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// tableStyles returns the shared table styling for a palette. Every
// table screen installs it at construction and SetTheme reinstalls it
// after a runtime theme change, so the two paths cannot drift.
func tableStyles(th theme.Theme) table.Styles {
	selected := lipgloss.NewStyle().
		Foreground(th.Background).Background(th.Primary)
	if th.Mono {
		// No color is available: reverse video keeps the cursor row
		// visible without adding a marker column.
		selected = selected.Reverse(true)
	}
	return table.Styles{
		Header:   lipgloss.NewStyle().Bold(true).Foreground(th.Secondary).PaddingRight(1),
		Cell:     lipgloss.NewStyle().PaddingRight(1),
		Selected: selected,
	}
}
