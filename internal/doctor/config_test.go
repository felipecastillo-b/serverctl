package doctor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/felipecastillo-b/serverctl/internal/config"
)

func TestConfigCheck(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		want   Status
		detail string
	}{
		{
			name:   "missing file uses defaults",
			want:   Pass,
			detail: "defaults",
		},
		{
			name: "valid file",
			body: "theme: dark\nrefresh_seconds: 2\n",
			want: Pass,
		},
		{
			name:   "invalid yaml",
			body:   "theme: [\n",
			want:   Fail,
			detail: "parse config",
		},
		{
			name:   "invalid theme",
			body:   "theme: nope\n",
			want:   Fail,
			detail: "theme must be",
		},
		{
			name:   "invalid interval",
			body:   "intervals: {logs: 0}\n",
			want:   Fail,
			detail: "intervals.logs",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if tt.body != "" {
				if err := os.WriteFile(path, []byte(tt.body), 0o600); err != nil {
					t.Fatalf("write config: %v", err)
				}
			}

			res := configCheck(path, os.Stat, config.Load, func(config.Config) error {
				return nil
			}).Run(context.Background())

			if res.Status != tt.want {
				t.Errorf("status = %v, want %v (detail %q)", res.Status, tt.want, res.Detail)
			}
			if tt.detail != "" && !strings.Contains(res.Detail, tt.detail) {
				t.Errorf("detail = %q, want it to contain %q", res.Detail, tt.detail)
			}
			if res.Status == Fail && res.Fix == "" {
				t.Error("failed config check has no fix advice")
			}
		})
	}
}

func TestConfigCheckValidationFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("theme: dark\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	res := configCheck(path, os.Stat, config.Load, func(config.Config) error {
		return errors.New("invalid keybinding override")
	}).Run(context.Background())

	if res.Status != Fail {
		t.Errorf("status = %v, want Fail", res.Status)
	}
	if !strings.Contains(res.Detail, "invalid keybinding override") {
		t.Errorf("detail = %q, want the validation error", res.Detail)
	}
}

func TestConfigCheckAccessFailure(t *testing.T) {
	stat := func(string) (os.FileInfo, error) { return nil, os.ErrPermission }

	res := configCheck("/home/user/config.yaml", stat, config.Load, nil).Run(context.Background())

	if res.Status != Fail {
		t.Errorf("status = %v, want Fail", res.Status)
	}
	if !strings.Contains(res.Fix, "permissions") {
		t.Errorf("fix = %q, want a permissions hint", res.Fix)
	}
}
