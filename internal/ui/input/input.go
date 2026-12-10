// Package input builds the text inputs shared by the command palette and
// the filterable screens.
package input

import (
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"

	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// NewFilter returns a textinput with the bubbles defaults except for the
// placeholder and completion colors: their built-in ANSI colors would leak
// into a NO_COLOR session, so mono mode clears them. Prompt, text and
// cursor styles are already colorless by default.
func NewFilter(th theme.Theme) textinput.Model {
	f := textinput.New()
	if th.Mono {
		f.PlaceholderStyle = lipgloss.NewStyle()
		f.CompletionStyle = lipgloss.NewStyle()
	}
	return f
}
