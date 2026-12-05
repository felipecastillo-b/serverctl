package screens

import (
	"testing"

	"github.com/felipecastillo-b/serverctl/internal/collectors"
	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// TestEveryScreenRestylesOnThemeChange pins the shell contract: every
// module screen accepts a runtime theme change so the command palette
// can restyle the live UI without rebuilding it.
func TestEveryScreenRestylesOnThemeChange(t *testing.T) {
	list := All(theme.Dark(), SourcesFromSystem(collectors.New("../../collectors/testdata")), Cadences{}, nil, NavKeys{})
	for i, s := range list {
		setter, ok := s.(ThemeSetter)
		if !ok {
			t.Errorf("screen %d (%s) does not implement ThemeSetter", i, s.Title())
			continue
		}
		setter.SetTheme(theme.Dracula())
	}
}

// TestProcessesSetThemeUpdatesPalette keeps one concrete screen honest:
// SetTheme stores the new palette on the screen that owns the state.
func TestProcessesSetThemeUpdatesPalette(t *testing.T) {
	p := newProcesses(collectors.New("../../collectors/testdata"), theme.Dark(), &fakeSender{}, nil)
	p.SetTheme(theme.Dracula())
	if p.theme.Name != "dracula" {
		t.Fatalf("theme = %q, want dracula", p.theme.Name)
	}
}

// TestLogsSetThemeInvalidatesRenderedLines pins the cache rule: the
// priority-colored lines carry the old palette's SGR sequences, so a
// theme change must force the next View to recompose them.
func TestLogsSetThemeInvalidatesRenderedLines(t *testing.T) {
	s := newLogs(&fakeJournal{}, theme.Dark(), 0, nil)
	s.dirty = false
	s.SetTheme(theme.Dracula())
	if s.theme.Name != "dracula" {
		t.Fatalf("theme = %q, want dracula", s.theme.Name)
	}
	if !s.dirty {
		t.Fatal("SetTheme must mark the rendered line cache dirty")
	}
}
