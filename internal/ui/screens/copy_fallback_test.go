package screens

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

// fakeLook returns a lookup that resolves only the named tools.
func fakeLook(found ...string) func(string) (string, error) {
	return func(name string) (string, error) {
		for _, tool := range found {
			if tool == name {
				return "/usr/bin/" + name, nil
			}
		}
		return "", errors.New("not found")
	}
}

func toolNames(tools []clipboardTool) []string {
	names := make([]string, len(tools))
	for i, tool := range tools {
		names[i] = tool.name
	}
	return names
}

func TestClipboardTools(t *testing.T) {
	tests := []struct {
		name string
		mode string
		look func(string) (string, error)
		want []string
	}{
		{
			name: "empty mode stays on OSC52",
			mode: "",
			look: fakeLook(clipboardWlCopy),
		},
		{
			name: "explicit OSC52 stays on OSC52",
			mode: "osc52",
			look: fakeLook(clipboardWlCopy),
		},
		{
			name: "auto keeps every found tool in order",
			mode: clipboardAuto,
			look: fakeLook(clipboardXsel, clipboardWlCopy),
			want: []string{clipboardWlCopy, clipboardXsel},
		},
		{
			name: "auto finds nothing",
			mode: clipboardAuto,
			look: fakeLook(),
		},
		{
			name: "explicit tool missing",
			mode: clipboardXclip,
			look: fakeLook(clipboardWlCopy),
		},
		{
			name: "explicit tool resolved",
			mode: clipboardXsel,
			look: fakeLook(clipboardXsel),
			want: []string{clipboardXsel},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tools := clipboardTools(tc.mode, tc.look)
			if got := toolNames(tools); strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Errorf("clipboardTools(%q) = %v, want %v", tc.mode, got, tc.want)
			}
			for _, tool := range tools {
				if tool.path != "/usr/bin/"+tool.name {
					t.Errorf("tool %q path = %q", tool.name, tool.path)
				}
			}
		})
	}
}

func TestClipboardToolArgs(t *testing.T) {
	tests := []struct {
		tool string
		want []string
	}{
		{clipboardWlCopy, nil},
		{clipboardXclip, []string{"-selection", "clipboard"}},
		{clipboardXsel, []string{"--clipboard", "--input"}},
	}
	for _, tc := range tests {
		t.Run(tc.tool, func(t *testing.T) {
			got := clipboardToolArgs(tc.tool)
			if len(got) != len(tc.want) {
				t.Fatalf("args = %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("args = %v, want %v", got, tc.want)
				}
			}
		})
	}
}

func TestFallbackCopierPrefersTool(t *testing.T) {
	var ranPath string
	var ranArgs []string
	var ranText string
	osc52Called := false

	run := func(_ context.Context, path string, args []string, stdin io.Reader) error {
		ranPath, ranArgs = path, args
		body, err := io.ReadAll(stdin)
		if err != nil {
			t.Fatalf("read stdin: %v", err)
		}
		ranText = string(body)
		return nil
	}
	tools := []clipboardTool{{
		name: clipboardXclip, path: "/usr/bin/xclip",
		args: []string{"-selection", "clipboard"},
	}}
	copier := fallbackCopier(tools, func(string) { osc52Called = true }, run)

	copier("web\trunning\tnginx:1.27")

	if osc52Called {
		t.Error("a successful tool must not also emit OSC52")
	}
	if ranPath != "/usr/bin/xclip" || strings.Join(ranArgs, " ") != "-selection clipboard" {
		t.Errorf("tool invocation = %q %v", ranPath, ranArgs)
	}
	if ranText != "web\trunning\tnginx:1.27" {
		t.Errorf("tool stdin = %q, want the copied text", ranText)
	}
}

func TestFallbackCopierTriesNextTool(t *testing.T) {
	var ran []string
	run := func(_ context.Context, path string, _ []string, _ io.Reader) error {
		ran = append(ran, path)
		if strings.HasSuffix(path, clipboardWlCopy) {
			return errors.New("no compositor")
		}
		return nil
	}
	tools := []clipboardTool{
		{name: clipboardWlCopy, path: "/usr/bin/wl-copy"},
		{name: clipboardXclip, path: "/usr/bin/xclip"},
	}
	osc52Called := false
	copier := fallbackCopier(tools, func(string) { osc52Called = true }, run)

	copier("sshd.service\tfailed")

	if osc52Called {
		t.Error("a later successful tool must not also emit OSC52")
	}
	if got, want := strings.Join(ran, ","), "/usr/bin/wl-copy,/usr/bin/xclip"; got != want {
		t.Errorf("tool order = %s, want %s", got, want)
	}
}

func TestFallbackCopierFallsBackOnToolError(t *testing.T) {
	var osc52Text string
	run := func(context.Context, string, []string, io.Reader) error {
		return errors.New("no display")
	}
	tools := []clipboardTool{{name: clipboardWlCopy, path: "/usr/bin/wl-copy"}}
	copier := fallbackCopier(tools, func(text string) { osc52Text = text }, run)

	copier("sshd.service\tfailed")

	if osc52Text != "sshd.service\tfailed" {
		t.Errorf("OSC52 fallback = %q, want the copied text", osc52Text)
	}
}
