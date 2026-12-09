package screens_test

import (
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/felipecastillo-b/serverctl/internal/demo"
	"github.com/felipecastillo-b/serverctl/internal/ui/screens"
	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// TestA7DemoCopyIsNoop proves the demo source keeps its no-op clipboard
// sink, even for the rows the new copy actions expose.
func TestA7DemoCopyIsNoop(t *testing.T) {
	src := demo.Sources()
	if src.Copy == nil ||
		reflect.ValueOf(src.Copy).Pointer() != reflect.ValueOf(demo.NoopCopy).Pointer() {
		t.Fatal("demo Sources.Copy is not NoopCopy")
	}
}

// TestA7AllInstallsInjectedCopier proves the registry hands the source
// bundle's copier to every table screen: each one copies a tab-separated
// row through the injected recorder.
func TestA7AllInstallsInjectedCopier(t *testing.T) {
	var got []string
	src := demo.Sources()
	src.Copy = func(text string) { got = append(got, text) }
	list := screens.All(theme.Dark(), src, screens.DefaultCadences(), nil, screens.NavKeys{})
	cases := []struct {
		name     string
		screen   screens.Screen
		collects int
	}{
		{"processes", list[screens.Processes], 1},
		{"services", list[screens.Services], 1},
		{"storage", list[screens.Storage], 1},
		{"network", list[screens.Network], 2},
		{"users", list[screens.Users], 2},
		{"containers", list[screens.Containers], 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.screen
			msg := s.Init()()
			if batch, ok := msg.(tea.BatchMsg); ok {
				for i := 0; i < tc.collects && i < len(batch); i++ {
					s, _ = s.Update(batch[i]())
				}
			} else {
				s, _ = s.Update(msg)
			}
			before := len(got)
			if _, _, handled := s.UpdateKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")}); !handled {
				t.Fatal("y not claimed")
			}
			if len(got) != before+1 || !strings.Contains(got[len(got)-1], "\t") {
				t.Fatalf("injected copier missed the table payload: %q", got[before:])
			}
		})
	}
}
