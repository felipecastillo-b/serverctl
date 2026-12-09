package screens

import (
	"context"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/felipecastillo-b/serverctl/internal/core"
	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

var a7Now = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

// TestA7CopySelectedAndFilteredRow pins the cursor's row after sorting and
// filtering: the payload follows the visible selection, never the raw
// listing order.
func TestA7CopySelectedAndFilteredRow(t *testing.T) {
	p := newProcesses(nil, theme.Dark(), &fakeSender{}, nil)
	p.now = func() time.Time { return a7Now }
	p.procs = []core.Process{
		{PID: 1, Name: "alpha", User: "root", RSS: 1, StartTime: a7Now},
		{PID: 2, Name: "beta", User: "root", RSS: 1, StartTime: a7Now, CpuPct: 50},
	}
	p.loaded = true
	p.reapply()
	var got string
	p.setCopier(func(text string) { got = text })

	// CPU sort is descending, so beta is row 0 and alpha is row 1.
	p.table.SetCursor(1)
	if _, _, handled := p.UpdateKey(keyMsg("y")); !handled {
		t.Fatal("y not claimed")
	}
	if !strings.Contains(got, "alpha") || strings.Contains(got, "beta") ||
		strings.Count(got, "\t") != 5 {
		t.Errorf("selected-row payload = %q", got)
	}

	p.filter.SetValue("beta")
	p.reapply()
	p.table.SetCursor(0)
	if _, _, handled := p.UpdateKey(keyMsg("y")); !handled {
		t.Fatal("filtered y not claimed")
	}
	if !strings.Contains(got, "beta") || strings.Contains(got, "alpha") ||
		strings.Count(got, "\t") != 5 {
		t.Errorf("filtered payload = %q", got)
	}
}

// TestA7EmptyTableNoopEveryView proves every table view treats an empty
// listing as a no-op: claimed key, no copier call, no feedback.
func TestA7EmptyTableNoopEveryView(t *testing.T) {
	storageDisks := func() Screen {
		s := newStorage(nil, theme.Dark(), 0, nil)
		s.toggleView()
		return s
	}
	networkPorts := func() Screen {
		n := newNetwork(nil, nil, theme.Dark(), 0, 0, nil)
		n.cycleView()
		return n
	}
	networkConns := func() Screen {
		n := newNetwork(nil, nil, theme.Dark(), 0, 0, nil)
		n.cycleView()
		n.cycleView()
		return n
	}
	attempts := func() Screen {
		a := newAccess(nil, nil, theme.Dark(), 0, 0, nil)
		a.cycleView()
		return a
	}
	cases := []struct {
		name string
		s    Screen
	}{
		{"processes", newProcesses(nil, theme.Dark(), &fakeSender{}, nil)},
		{"services", newServices(nil, theme.Dark(), &fakeManager{}, 0, nil)},
		{"containers", newContainers(nil, theme.Dark(), 0, nil)},
		{"storage filesystems", newStorage(nil, theme.Dark(), 0, nil)},
		{"storage disks", storageDisks()},
		{"network interfaces", newNetwork(nil, nil, theme.Dark(), 0, 0, nil)},
		{"network ports", networkPorts()},
		{"network connections", networkConns()},
		{"users sessions", newAccess(nil, nil, theme.Dark(), 0, 0, nil)},
		{"users attempts", attempts()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			copier := func(string) { called = true }
			switch v := tc.s.(type) {
			case *processes:
				v.setCopier(copier)
			case *services:
				v.setCopier(copier)
			case *containers:
				v.setCopier(copier)
			case *storage:
				v.setCopier(copier)
			case *network:
				v.setCopier(copier)
			case *access:
				v.setCopier(copier)
			}
			_, cmd, handled := tc.s.UpdateKey(keyMsg("y"))
			if !handled || cmd != nil || called {
				t.Errorf("empty table: handled=%v cmd=%v copied=%v", handled, cmd, called)
			}
			if strings.Contains(tc.s.View(100, 24), "copied") {
				t.Error("empty table showed the copied note")
			}
		})
	}
}

// TestA7CopyNoteTimer pins the real two-second feedback window and its
// clear message.
func TestA7CopyNoteTimer(t *testing.T) {
	p := newProcesses(nil, theme.Dark(), &fakeSender{}, nil)
	p.procs = []core.Process{{PID: 1, Name: "init"}}
	p.loaded = true
	p.reapply()
	p.setCopier(func(string) {})
	_, cmd, handled := p.UpdateKey(keyMsg("y"))
	if !handled || cmd == nil {
		t.Fatal("y must arm the note")
	}
	start := time.Now()
	msg := cmd()
	if elapsed := time.Since(start); elapsed < 1900*time.Millisecond || elapsed > 3500*time.Millisecond {
		t.Errorf("timer = %v, want about 2s", elapsed)
	}
	p.Update(msg)
	if strings.Contains(p.View(100, 24), "copied") {
		t.Error("note did not clear")
	}
}

// TestA7CopyRebindingEveryTable proves copy is a default-y, rebindable
// screen_keys action on every table screen.
func TestA7CopyRebindingEveryTable(t *testing.T) {
	build := map[string]func(map[string]string) Screen{
		"processes":  func(o map[string]string) Screen { return newProcesses(nil, theme.Dark(), &fakeSender{}, o) },
		"services":   func(o map[string]string) Screen { return newServices(nil, theme.Dark(), &fakeManager{}, 0, o) },
		"containers": func(o map[string]string) Screen { return newContainers(nil, theme.Dark(), 0, o) },
		"storage":    func(o map[string]string) Screen { return newStorage(nil, theme.Dark(), 0, o) },
		"network":    func(o map[string]string) Screen { return newNetwork(nil, nil, theme.Dark(), 0, 0, o) },
		"users":      func(o map[string]string) Screen { return newAccess(nil, nil, theme.Dark(), 0, 0, o) },
	}
	for name, buildScreen := range build {
		def, reb := buildScreen(nil), buildScreen(map[string]string{"copy": "C"})
		found := false
		for _, b := range def.Hints() {
			if h := b.Help(); h.Key == "y" && h.Desc == "copy row" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: help lacks y copy row", name)
		}
		if _, _, handled := reb.UpdateKey(keyMsg("y")); handled {
			t.Errorf("%s: y still claimed after rebinding", name)
		}
		if _, _, handled := reb.UpdateKey(keyMsg("C")); !handled {
			t.Errorf("%s: rebound C not claimed", name)
		}
	}
	if err := ValidateScreenKeys(map[string]map[string]string{
		"processes": {"copy": "C"}, "services": {"copy": "C"},
		"storage": {"copy": "C"}, "network": {"copy": "C"},
		"users": {"copy": "C"}, "containers": {"copy": "C"},
	}); err != nil {
		t.Errorf("copy rejected by ValidateScreenKeys: %v", err)
	}
}

// TestA7ClipboardFallbackDecisions pins the auto order, the shared
// deadline, stdin delivery, the single OSC52 fallback and the OSC52-only
// resolution when no tool exists.
func TestA7ClipboardFallbackDecisions(t *testing.T) {
	names := func(tools []clipboardTool) string {
		out := make([]string, len(tools))
		for i, tool := range tools {
			out[i] = tool.name
		}
		return strings.Join(out, ",")
	}
	tools := clipboardTools(clipboardAuto, fakeLook("xsel", "xclip", "wl-copy"))
	if got := names(tools); got != "wl-copy,xclip,xsel" {
		t.Fatalf("auto order = %s", got)
	}

	var deadlines []time.Time
	run := func(ctx context.Context, path string, _ []string, stdin io.Reader) error {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Fatal("no deadline")
		}
		deadlines = append(deadlines, deadline)
		body, _ := io.ReadAll(stdin)
		if string(body) != "a\tb" {
			t.Fatalf("stdin = %q", body)
		}
		if strings.HasSuffix(path, "wl-copy") || strings.HasSuffix(path, "xclip") {
			return io.ErrUnexpectedEOF
		}
		return nil
	}
	osc := 0
	fallbackCopier(tools, func(string) { osc++ }, run)("a\tb")
	if osc != 0 {
		t.Error("successful tool also emitted OSC52")
	}
	for i := 1; i < len(deadlines); i++ {
		if !deadlines[i].Equal(deadlines[0]) {
			t.Error("attempt spans more than one deadline")
		}
	}

	osc = 0
	fail := func(context.Context, string, []string, io.Reader) error {
		return io.ErrUnexpectedEOF
	}
	fallbackCopier(tools, func(string) { osc++ }, fail)("a\tb")
	if osc != 1 {
		t.Errorf("all failing tools emitted OSC52 %d times, want 1", osc)
	}

	t.Setenv("PATH", t.TempDir())
	want := reflect.ValueOf(DefaultCopier).Pointer()
	for _, mode := range []string{"", "osc52", "auto", "wl-copy", "xclip", "xsel"} {
		if reflect.ValueOf(NewCopier(mode)).Pointer() != want {
			t.Errorf("NewCopier(%q) is not the OSC52 default when missing", mode)
		}
	}
}
