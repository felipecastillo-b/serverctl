// Package theme defines the built-in color palettes of serverctl:
// dark, light, dracula, nord, gruvbox, catppuccin, solarized,
// tokyo-night and high-contrast. Every UI component derives its
// lipgloss styles from a Theme. Mono is the runtime palette used when
// NO_COLOR is active: every color role is empty, so components keep
// their layout and non-color attributes only.
package theme

import "github.com/charmbracelet/lipgloss"

// Theme is the color set shared by all UI components.
type Theme struct {
	// Name identifies the palette: one of the built-in preset names.
	Name string
	// Mono marks the runtime no-color palette. Components then skip
	// color styling and rely on reverse/bold attributes plus glyphs.
	Mono       bool
	Background lipgloss.Color
	Foreground lipgloss.Color
	Primary    lipgloss.Color
	Secondary  lipgloss.Color
	Accent     lipgloss.Color
	Success    lipgloss.Color
	Warning    lipgloss.Color
	Danger     lipgloss.Color
	Muted      lipgloss.Color
	Border     lipgloss.Color
}

// Dark returns the default palette: deep slate background, soft light text,
// cool primary tones with warm accents for warnings.
func Dark() Theme {
	return Theme{
		Name:       "dark",
		Background: lipgloss.Color("#0f172a"),
		Foreground: lipgloss.Color("#e2e8f0"),
		Primary:    lipgloss.Color("#38bdf8"),
		Secondary:  lipgloss.Color("#818cf8"),
		Accent:     lipgloss.Color("#22d3ee"),
		Success:    lipgloss.Color("#34d399"),
		Warning:    lipgloss.Color("#fbbf24"),
		Danger:     lipgloss.Color("#f87171"),
		Muted:      lipgloss.Color("#64748b"),
		Border:     lipgloss.Color("#334155"),
	}
}

// Light returns the light palette: off-white background, dark text,
// with the same accent family adjusted for contrast.
func Light() Theme {
	return Theme{
		Name:       "light",
		Background: lipgloss.Color("#f8fafc"),
		Foreground: lipgloss.Color("#1e293b"),
		Primary:    lipgloss.Color("#0284c7"),
		Secondary:  lipgloss.Color("#4f46e5"),
		Accent:     lipgloss.Color("#0891b2"),
		Success:    lipgloss.Color("#059669"),
		Warning:    lipgloss.Color("#b45309"),
		Danger:     lipgloss.Color("#dc2626"),
		// Muted is slate-600, one step darker than the dark palette's
		// slate-500: the previously shared #64748b sat at a borderline
		// 4.55:1 on this background, while #475569 reads at 7.24:1 —
		// comfortable AA for the secondary text and bar remainders
		// this role carries.
		Muted:  lipgloss.Color("#475569"),
		Border: lipgloss.Color("#cbd5e1"),
	}
}

// Dracula returns the Dracula palette: the canonical background,
// foreground and accent family, with the comment color carrying the
// muted role.
func Dracula() Theme {
	return Theme{
		Name:       "dracula",
		Background: lipgloss.Color("#282a36"),
		Foreground: lipgloss.Color("#f8f8f2"),
		Primary:    lipgloss.Color("#8be9fd"),
		Secondary:  lipgloss.Color("#bd93f9"),
		Accent:     lipgloss.Color("#ff79c6"),
		Success:    lipgloss.Color("#50fa7b"),
		Warning:    lipgloss.Color("#f1fa8c"),
		Danger:     lipgloss.Color("#ff5555"),
		Muted:      lipgloss.Color("#6272a4"),
		Border:     lipgloss.Color("#44475a"),
	}
}

// Nord returns the Nord palette. Muted is a lightened nord3 rather
// than the canonical #4c566a: the latter reads at 1.7:1 on the nord0
// background, below the 3:1 muted threshold.
func Nord() Theme {
	return Theme{
		Name:       "nord",
		Background: lipgloss.Color("#2e3440"),
		Foreground: lipgloss.Color("#eceff4"),
		Primary:    lipgloss.Color("#88c0d0"),
		Secondary:  lipgloss.Color("#81a1c1"),
		Accent:     lipgloss.Color("#8fbcbb"),
		Success:    lipgloss.Color("#a3be8c"),
		Warning:    lipgloss.Color("#ebcb8b"),
		Danger:     lipgloss.Color("#bf616a"),
		Muted:      lipgloss.Color("#7b88a1"),
		Border:     lipgloss.Color("#4c566a"),
	}
}

// Gruvbox returns the Gruvbox dark palette with the canonical accent
// family; warning uses the orange rather than the yellow accent so
// threshold warnings stay distinguishable from highlights.
func Gruvbox() Theme {
	return Theme{
		Name:       "gruvbox",
		Background: lipgloss.Color("#282828"),
		Foreground: lipgloss.Color("#ebdbb2"),
		Primary:    lipgloss.Color("#83a598"),
		Secondary:  lipgloss.Color("#d3869b"),
		Accent:     lipgloss.Color("#fabd2f"),
		Success:    lipgloss.Color("#b8bb26"),
		Warning:    lipgloss.Color("#fe8019"),
		Danger:     lipgloss.Color("#fb4934"),
		Muted:      lipgloss.Color("#928374"),
		Border:     lipgloss.Color("#504945"),
	}
}

// Catppuccin returns the Catppuccin Mocha palette. Muted uses overlay1
// rather than the canonical overlay0 comment color: overlay0 reads at
// 3.36:1 on the base background, borderline for the secondary text and
// bar remainders this role carries, while overlay1 reads at 4.44:1.
func Catppuccin() Theme {
	return Theme{
		Name:       "catppuccin",
		Background: lipgloss.Color("#1e1e2e"),
		Foreground: lipgloss.Color("#cdd6f4"),
		Primary:    lipgloss.Color("#89b4fa"),
		Secondary:  lipgloss.Color("#b4befe"),
		Accent:     lipgloss.Color("#94e2d5"),
		Success:    lipgloss.Color("#a6e3a1"),
		Warning:    lipgloss.Color("#f9e2af"),
		Danger:     lipgloss.Color("#f38ba8"),
		Muted:      lipgloss.Color("#7f849c"),
		Border:     lipgloss.Color("#313244"),
	}
}

// Solarized returns the Solarized Dark palette. Foreground uses base1
// rather than base0 for stronger body-text contrast, and muted uses
// base00 rather than base01: base01 reads at 2.79:1 on base03, below
// the 3:1 muted threshold.
func Solarized() Theme {
	return Theme{
		Name:       "solarized",
		Background: lipgloss.Color("#002b36"),
		Foreground: lipgloss.Color("#93a1a1"),
		Primary:    lipgloss.Color("#268bd2"),
		Secondary:  lipgloss.Color("#6c71c4"),
		Accent:     lipgloss.Color("#2aa198"),
		Success:    lipgloss.Color("#859900"),
		Warning:    lipgloss.Color("#b58900"),
		Danger:     lipgloss.Color("#dc322f"),
		Muted:      lipgloss.Color("#657b83"),
		Border:     lipgloss.Color("#586e75"),
	}
}

// TokyoNight returns the Tokyo Night palette. Muted is a lightened
// comment tone: the canonical comment color reads at 2.76:1 on the
// night background, below the 3:1 muted threshold.
func TokyoNight() Theme {
	return Theme{
		Name:       "tokyo-night",
		Background: lipgloss.Color("#1a1b26"),
		Foreground: lipgloss.Color("#c0caf5"),
		Primary:    lipgloss.Color("#7aa2f7"),
		Secondary:  lipgloss.Color("#bb9af7"),
		Accent:     lipgloss.Color("#7dcfff"),
		Success:    lipgloss.Color("#9ece6a"),
		Warning:    lipgloss.Color("#e0af68"),
		Danger:     lipgloss.Color("#f7768e"),
		Muted:      lipgloss.Color("#737aa2"),
		Border:     lipgloss.Color("#292e42"),
	}
}

// HighContrast returns the high-contrast palette: pure black background,
// white body text and fully saturated accents, so every color role clears
// WCAG AA (and body text clears AAA) on its own background.
func HighContrast() Theme {
	return Theme{
		Name:       "high-contrast",
		Background: lipgloss.Color("#000000"),
		Foreground: lipgloss.Color("#ffffff"),
		Primary:    lipgloss.Color("#00ffff"),
		Secondary:  lipgloss.Color("#ffff00"),
		Accent:     lipgloss.Color("#ff00ff"),
		Success:    lipgloss.Color("#00ff00"),
		Warning:    lipgloss.Color("#ffaa00"),
		Danger:     lipgloss.Color("#ff5555"),
		Muted:      lipgloss.Color("#bbbbbb"),
		Border:     lipgloss.Color("#888888"),
	}
}

// Mono returns the runtime no-color palette: every color role is empty, so
// lipgloss emits no color sequences, and Mono is set so components switch
// their selection cues to reverse video and glyphs. It is selected when
// NO_COLOR (or CLICOLOR=0) is active, never by config name.
func Mono() Theme {
	return Theme{Name: "mono", Mono: true}
}

// FromName maps a config theme name to its palette; unknown names fall back
// to Dark. Config validation already rejects unknown names, so this is a
// defensive default.
func FromName(name string) Theme {
	switch name {
	case "light":
		return Light()
	case "dracula":
		return Dracula()
	case "nord":
		return Nord()
	case "gruvbox":
		return Gruvbox()
	case "catppuccin":
		return Catppuccin()
	case "solarized":
		return Solarized()
	case "tokyo-night":
		return TokyoNight()
	case "high-contrast":
		return HighContrast()
	default:
		return Dark()
	}
}
