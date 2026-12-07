package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestTerminalCheck(t *testing.T) {
	tests := []struct {
		name   string
		env    map[string]string
		run    func(context.Context, string, ...string) ([]byte, error)
		want   Status
		detail string
		fix    string
	}{
		{
			name:   "plain terminal",
			env:    map[string]string{"TERM": "xterm-256color"},
			want:   Pass,
			detail: "xterm-256color",
		},
		{
			name:   "dumb terminal",
			env:    map[string]string{"TERM": "dumb"},
			want:   Warn,
			detail: "TERM",
			fix:    "TERM=",
		},
		{
			name:   "missing TERM",
			env:    map[string]string{},
			want:   Warn,
			detail: "TERM",
			fix:    "TERM=",
		},
		{
			name:   "tmux clipboard on",
			env:    map[string]string{"TERM": "screen-256color", "TMUX": "1"},
			run:    func(context.Context, string, ...string) ([]byte, error) { return []byte("set-clipboard on\n"), nil },
			want:   Pass,
			detail: "set-clipboard is on",
		},
		{
			name:   "tmux clipboard off",
			env:    map[string]string{"TERM": "screen-256color", "TMUX": "1"},
			run:    func(context.Context, string, ...string) ([]byte, error) { return []byte("set-clipboard off\n"), nil },
			want:   Warn,
			detail: "set-clipboard is off",
			fix:    "set-clipboard on",
		},
		{
			name:   "tmux query fails",
			env:    map[string]string{"TERM": "screen-256color", "TMUX": "1"},
			run:    func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("tmux: not found") },
			want:   Warn,
			detail: "could not be queried",
			fix:    "set-clipboard on",
		},
		{
			name:   "tmux output unparsed",
			env:    map[string]string{"TERM": "screen-256color", "TMUX": "1"},
			run:    func(context.Context, string, ...string) ([]byte, error) { return []byte(""), nil },
			want:   Warn,
			detail: "could not be parsed",
			fix:    "set-clipboard on",
		},
		{
			name:   "ssh note",
			env:    map[string]string{"TERM": "xterm-256color", "SSH_CONNECTION": "10.0.0.1 22 10.0.0.2 22"},
			want:   Pass,
			detail: "over SSH",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getenv := func(key string) string { return tt.env[key] }
			res := terminalCheck(getenv, tt.run).Run(context.Background())

			if res.Status != tt.want {
				t.Errorf("status = %v, want %v (detail %q)", res.Status, tt.want, res.Detail)
			}
			if !strings.Contains(res.Detail, tt.detail) {
				t.Errorf("detail = %q, want it to contain %q", res.Detail, tt.detail)
			}
			if tt.fix != "" && !strings.Contains(res.Fix, tt.fix) {
				t.Errorf("fix = %q, want it to contain %q", res.Fix, tt.fix)
			}
		})
	}
}
