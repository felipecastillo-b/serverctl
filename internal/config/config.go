// Package config loads serverctl's user configuration from a YAML file.
package config

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Valid values for Config.Theme.
const (
	ThemeDark         = "dark"
	ThemeLight        = "light"
	ThemeDracula      = "dracula"
	ThemeNord         = "nord"
	ThemeGruvbox      = "gruvbox"
	ThemeCatppuccin   = "catppuccin"
	ThemeSolarized    = "solarized"
	ThemeTokyoNight   = "tokyo-night"
	ThemeHighContrast = "high-contrast"
)

// ThemeNames returns every accepted Config.Theme value in the order the
// README documents them.
func ThemeNames() []string {
	return []string{
		ThemeDark,
		ThemeLight,
		ThemeDracula,
		ThemeNord,
		ThemeGruvbox,
		ThemeCatppuccin,
		ThemeSolarized,
		ThemeTokyoNight,
		ThemeHighContrast,
	}
}

// DefaultRefreshSeconds is how often screens refresh their data by default.
const DefaultRefreshSeconds = 2

// ClipboardFallback values. The empty string (the default) keeps OSC52 as
// the only clipboard path; the other values prefer a local tool first and
// fall back to OSC52 when it is missing or fails.
const (
	ClipboardFallbackOSC52  = "osc52"
	ClipboardFallbackAuto   = "auto"
	ClipboardFallbackWlCopy = "wl-copy"
	ClipboardFallbackXclip  = "xclip"
	ClipboardFallbackXsel   = "xsel"
)

// ClipboardFallbackNames returns every accepted ClipboardFallback value in
// the order the error message lists them.
func ClipboardFallbackNames() []string {
	return []string{
		ClipboardFallbackOSC52,
		ClipboardFallbackAuto,
		ClipboardFallbackWlCopy,
		ClipboardFallbackXclip,
		ClipboardFallbackXsel,
	}
}

// The interval keys of the `intervals` section: one per self-ticked
// collection chain of ARCHITECTURE.md §3. The dotted names spell the
// two-chain screens, Network and Users.
const (
	IntervalServices          = "services"
	IntervalLogs              = "logs"
	IntervalStorage           = "storage"
	IntervalAttention         = "attention"
	IntervalNetworkInterfaces = "network.interfaces"
	IntervalNetworkSockets    = "network.sockets"
	IntervalPackages          = "packages"
	IntervalUsersSessions     = "users.sessions"
	IntervalUsersAttempts     = "users.attempts"
	IntervalContainers        = "containers"
)

// Config holds every user-tunable setting of serverctl.
type Config struct {
	// Theme is the UI palette name: one of the built-in presets
	// returned by ThemeNames.
	Theme string `yaml:"theme"`
	// RefreshSeconds is the base interval between data refreshes.
	RefreshSeconds int `yaml:"refresh_seconds"`
	// Keys overrides default keybindings: action name -> key string.
	Keys map[string]string `yaml:"keys"`
	// ScreenKeys overrides screen-local action bindings:
	// screen name -> action name -> key string.
	ScreenKeys map[string]map[string]string `yaml:"screen_keys"`
	// Intervals overrides the per-chain refresh cadences in seconds:
	// interval key -> seconds. Absent keys keep their defaults; a set
	// key overrides only its own chain (unlike Keys, which replaces
	// the whole map).
	Intervals map[string]int `yaml:"intervals"`
	// ClipboardFallback prefers a local clipboard tool (auto, wl-copy,
	// xclip or xsel) before OSC52. Empty and "osc52" mean OSC52 only;
	// empty is the default.
	ClipboardFallback string `yaml:"clipboard_fallback"`
}

// Default returns the built-in configuration used when no config file exists.
func Default() Config {
	return Config{
		Theme:          ThemeDark,
		RefreshSeconds: DefaultRefreshSeconds,
		Keys:           map[string]string{},
		ScreenKeys:     map[string]map[string]string{},
		Intervals:      DefaultIntervals(),
	}
}

// DefaultIntervals returns the built-in per-chain refresh cadences in
// seconds: the ARCHITECTURE.md §3 values the screens shipped with
// before they became configurable.
func DefaultIntervals() map[string]int {
	return map[string]int{
		IntervalServices:          5,
		IntervalLogs:              1,
		IntervalStorage:           30,
		IntervalAttention:         30,
		IntervalNetworkInterfaces: 2,
		IntervalNetworkSockets:    5,
		IntervalPackages:          30,
		IntervalUsersSessions:     10,
		IntervalUsersAttempts:     30,
		IntervalContainers:        10,
	}
}

// Cadence returns the configured refresh interval of the named chain
// as a duration. Keys come from the Interval* constants. A key missing
// from the map reads as the zero duration, which the screen
// constructors replace with the built-in default, so a hand-built
// Config with no intervals still boots on the §3 cadences.
func (c Config) Cadence(key string) time.Duration {
	return time.Duration(c.Intervals[key]) * time.Second
}

// Path returns the conventional config file location:
// $XDG_CONFIG_HOME/serverctl/config.yaml (or the OS equivalent).
func Path() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return filepath.Join(".", "serverctl.yaml")
	}
	return filepath.Join(base, "serverctl", "config.yaml")
}

// Load reads the YAML file at path and merges its values over the defaults,
// so a partial config file keeps every unset option at its default.
// A missing file is not an error: the defaults are returned as-is.
func Load(path string) (Config, error) {
	cfg := Default()

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}

	var file Config
	if err := yaml.Unmarshal(data, &file); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}

	if file.Theme != "" {
		cfg.Theme = file.Theme
	}
	if file.RefreshSeconds != 0 {
		cfg.RefreshSeconds = file.RefreshSeconds
	}
	if file.Keys != nil {
		cfg.Keys = file.Keys
	}
	if file.ScreenKeys != nil {
		cfg.ScreenKeys = file.ScreenKeys
	}
	if file.ClipboardFallback != "" {
		cfg.ClipboardFallback = file.ClipboardFallback
	}
	// Intervals merge per key, deliberately unlike the wholesale Keys
	// replace above: a set key overrides only its chain and absent keys
	// keep their defaults, so a partial intervals section never resets
	// the other cadences.
	for key, seconds := range file.Intervals {
		cfg.Intervals[key] = seconds
	}

	if err := cfg.validate(); err != nil {
		return Config{}, fmt.Errorf("invalid config %s: %w", path, err)
	}
	return cfg, nil
}

// validate rejects values that would break the UI or monitoring loop.
func (c Config) validate() error {
	names := ThemeNames()
	if !slices.Contains(names, c.Theme) {
		return fmt.Errorf("theme must be one of: %s, got %q", strings.Join(names, ", "), c.Theme)
	}
	if c.RefreshSeconds < 1 {
		return fmt.Errorf("refresh_seconds must be at least 1, got %d", c.RefreshSeconds)
	}
	if err := c.validateClipboardFallback(); err != nil {
		return err
	}
	if err := c.validateIntervals(); err != nil {
		return err
	}
	if err := c.validateScreenKeys(); err != nil {
		return err
	}
	return nil
}

// validateScreenKeys rejects screen-local overrides that could never
// bind: empty screen or action names and blank key strings. Unknown
// screen and action names are validated by the screens package in main,
// because only it knows the catalog of configurable actions.
func (c Config) validateScreenKeys() error {
	for _, screen := range slices.Sorted(maps.Keys(c.ScreenKeys)) {
		if strings.TrimSpace(screen) == "" {
			return errors.New("screen_keys has an empty screen name")
		}
		actions := c.ScreenKeys[screen]
		for _, action := range slices.Sorted(maps.Keys(actions)) {
			if strings.TrimSpace(action) == "" {
				return fmt.Errorf("screen_keys.%s has an empty action name", screen)
			}
			if strings.TrimSpace(actions[action]) == "" {
				return fmt.Errorf("screen_keys.%s.%s has an empty key", screen, action)
			}
		}
	}
	return nil
}

// validateClipboardFallback rejects an unknown fallback tool instead of
// silently ignoring the typo: the setting only takes effect when the tool
// exists, so a misspelt name would otherwise look like a broken clipboard.
// The empty value is the default and means OSC52 only.
func (c Config) validateClipboardFallback() error {
	if c.ClipboardFallback == "" {
		return nil
	}
	names := ClipboardFallbackNames()
	if !slices.Contains(names, c.ClipboardFallback) {
		return fmt.Errorf("clipboard_fallback must be one of: %s, got %q",
			strings.Join(names, ", "), c.ClipboardFallback)
	}
	return nil
}

// validateIntervals rejects interval values that would stall a
// collection chain. Unknown keys fail fast like the theme enum: a
// typo (say `network.interface`) silently keeping a default would be
// invisible to the user — nothing renders the resolved cadences — so
// Load reports it with the valid key list instead. Every set value
// must be at least 1 second, the refresh_seconds precedent.
func (c Config) validateIntervals() error {
	if len(c.Intervals) == 0 {
		return nil
	}
	builtin := DefaultIntervals()
	names := slices.Sorted(maps.Keys(builtin))
	for _, key := range slices.Sorted(maps.Keys(c.Intervals)) {
		if _, ok := builtin[key]; !ok {
			return fmt.Errorf("intervals key %q must be one of: %s", key, strings.Join(names, ", "))
		}
		if c.Intervals[key] < 1 {
			return fmt.Errorf("intervals.%s must be at least 1 second, got %d", key, c.Intervals[key])
		}
	}
	return nil
}
