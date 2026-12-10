package theme_test

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/felipecastillo-b/serverctl/internal/config"
	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// allPresets returns every built-in palette in the order the config
// documents them. Tests iterate this list so a new preset joins the
// contrast, zero-color and distinctness coverage automatically.
func allPresets() []theme.Theme {
	return []theme.Theme{
		theme.Dark(),
		theme.Light(),
		theme.Dracula(),
		theme.Nord(),
		theme.Gruvbox(),
		theme.Catppuccin(),
		theme.Solarized(),
		theme.TokyoNight(),
		theme.HighContrast(),
	}
}

func TestFromName(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"dark maps to dark", "dark", "dark"},
		{"light maps to light", "light", "light"},
		{"dracula maps to dracula", "dracula", "dracula"},
		{"nord maps to nord", "nord", "nord"},
		{"gruvbox maps to gruvbox", "gruvbox", "gruvbox"},
		{"catppuccin maps to catppuccin", "catppuccin", "catppuccin"},
		{"solarized maps to solarized", "solarized", "solarized"},
		{"tokyo-night maps to tokyo-night", "tokyo-night", "tokyo-night"},
		{"high-contrast maps to high-contrast", "high-contrast", "high-contrast"},
		{"unknown falls back to dark", "neon", "dark"},
		{"empty falls back to dark", "", "dark"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := theme.FromName(tt.input); got.Name != tt.want {
				t.Errorf("FromName(%q).Name = %q, want %q", tt.input, got.Name, tt.want)
			}
		})
	}
}

// TestPresetsMatchConfigThemeNames keeps the config enum and the theme
// package from drifting: every advertised name resolves to its own
// palette, and every built-in preset is advertised by the config.
func TestPresetsMatchConfigThemeNames(t *testing.T) {
	advertised := map[string]bool{}
	for _, name := range config.ThemeNames() {
		advertised[name] = true
		if got := theme.FromName(name).Name; got != name {
			t.Errorf("FromName(%q).Name = %q, want %q", name, got, name)
		}
	}
	for _, th := range allPresets() {
		if !advertised[th.Name] {
			t.Errorf("preset %q is missing from config.ThemeNames()", th.Name)
		}
	}
}

func TestPalettesAreDistinct(t *testing.T) {
	backgrounds := map[string]string{}
	foregrounds := map[string]string{}
	for _, th := range allPresets() {
		if prev, ok := backgrounds[string(th.Background)]; ok {
			t.Errorf("%s and %s share background %s", prev, th.Name, th.Background)
		}
		backgrounds[string(th.Background)] = th.Name
		if prev, ok := foregrounds[string(th.Foreground)]; ok {
			t.Errorf("%s and %s share foreground %s", prev, th.Name, th.Foreground)
		}
		foregrounds[string(th.Foreground)] = th.Name
	}
}

// TestMutedDiffersBetweenPalettes pins the m7b light-contrast fix:
// the light palette must not reuse the dark palette's muted hex, which
// sat at borderline contrast on the light background.
func TestMutedDiffersBetweenPalettes(t *testing.T) {
	if theme.Dark().Muted == theme.Light().Muted {
		t.Error("dark and light palettes must use different muted colors")
	}
}

// TestMutedContrastOnEveryBackground pins why the muted role can
// carry secondary text and the dashboard bar's empty cells: WCAG
// contrast of at least 3:1 on each palette's own background (the AA
// threshold for large-size text), a property the border role lacks on
// the light palette.
func TestMutedContrastOnEveryBackground(t *testing.T) {
	for _, th := range allPresets() {
		ratio := contrastRatio(th.Muted, th.Background)
		if ratio < 3 {
			t.Errorf("%s muted contrast = %.2f:1, want >= 3:1", th.Name, ratio)
		}
	}
}

// TestHighContrastRatios pins the stronger promise of the high-contrast
// preset: body text clears WCAG AAA (7:1) and every color role rendered as
// text clears AA (4.5:1) on the black background. Border stays decorative
// and exempt, like every other palette's.
func TestHighContrastRatios(t *testing.T) {
	th := theme.HighContrast()
	if ratio := contrastRatio(th.Foreground, th.Background); ratio < 7 {
		t.Errorf("foreground contrast = %.2f:1, want >= 7:1", ratio)
	}
	roles := map[string]lipgloss.Color{
		"Primary":   th.Primary,
		"Secondary": th.Secondary,
		"Accent":    th.Accent,
		"Success":   th.Success,
		"Warning":   th.Warning,
		"Danger":    th.Danger,
		"Muted":     th.Muted,
	}
	for role, color := range roles {
		if ratio := contrastRatio(color, th.Background); ratio < 4.5 {
			t.Errorf("%s contrast = %.2f:1, want >= 4.5:1", role, ratio)
		}
	}
}

// contrastRatio computes the WCAG 2.x contrast ratio of two colors:
// relative luminance per channel (linearized sRGB), lighter over
// darker with the 0.05 offsets.
func contrastRatio(a, b lipgloss.Color) float64 {
	la, ok := relativeLuminance(a)
	lb, ok2 := relativeLuminance(b)
	if !ok || !ok2 {
		return 0
	}
	lighter, darker := la, lb
	if lb > la {
		lighter, darker = lb, la
	}
	return (lighter + 0.05) / (darker + 0.05)
}

// relativeLuminance returns the WCAG relative luminance of a hex
// color; non-hex colors report failure, which surfaces as a zero
// contrast ratio in the calling test.
func relativeLuminance(c lipgloss.Color) (float64, bool) {
	hex := strings.TrimPrefix(string(c), "#")
	if len(hex) != 6 {
		return 0, false
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return 0, false
	}
	r := linearize(float64(v>>16&0xff) / 255)
	g := linearize(float64(v>>8&0xff) / 255)
	b := linearize(float64(v&0xff) / 255)
	return 0.2126*r + 0.7152*g + 0.0722*b, true
}

// linearize maps one sRGB channel to its WCAG luminance space.
func linearize(c float64) float64 {
	if c <= 0.03928 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func TestNoZeroColors(t *testing.T) {
	zero := lipgloss.Color("")

	for _, th := range allPresets() {
		colors := map[string]lipgloss.Color{
			"Background": th.Background,
			"Foreground": th.Foreground,
			"Primary":    th.Primary,
			"Secondary":  th.Secondary,
			"Accent":     th.Accent,
			"Success":    th.Success,
			"Warning":    th.Warning,
			"Danger":     th.Danger,
			"Muted":      th.Muted,
			"Border":     th.Border,
		}
		for field, color := range colors {
			if color == zero {
				t.Errorf("theme %s: %s must not be empty", th.Name, field)
			}
		}
	}
}

// TestMonoThemeIsColorless pins the runtime no-color palette: every color
// role is empty so lipgloss emits no color sequences, and Mono is set so
// components switch their selection cues to reverse video and glyphs.
func TestMonoThemeIsColorless(t *testing.T) {
	th := theme.Mono()
	if !th.Mono {
		t.Fatal("Mono() must set the Mono flag")
	}
	colors := map[string]lipgloss.Color{
		"Background": th.Background,
		"Foreground": th.Foreground,
		"Primary":    th.Primary,
		"Secondary":  th.Secondary,
		"Accent":     th.Accent,
		"Success":    th.Success,
		"Warning":    th.Warning,
		"Danger":     th.Danger,
		"Muted":      th.Muted,
		"Border":     th.Border,
	}
	for field, color := range colors {
		if color != lipgloss.Color("") {
			t.Errorf("mono %s = %q, want empty", field, color)
		}
	}
}
