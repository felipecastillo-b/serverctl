package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestPackagesCheck(t *testing.T) {
	tests := []struct {
		name    string
		manager func() (string, error)
		distro  func() string
		want    Status
		detail  string
	}{
		{
			name:    "manager detected",
			manager: func() (string, error) { return "pacman", nil },
			distro:  func() string { return "arch" },
			want:    Pass,
			detail:  "pacman on arch",
		},
		{
			name:    "manager detected without distro",
			manager: func() (string, error) { return "dpkg", nil },
			distro:  func() string { return "" },
			want:    Pass,
			detail:  "dpkg",
		},
		{
			name:    "no manager",
			manager: func() (string, error) { return "", errors.New("no supported package manager found") },
			want:    Warn,
			detail:  "no supported package manager",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := packagesCheck(tt.manager, tt.distro).Run(context.Background())

			if res.Status != tt.want {
				t.Errorf("status = %v, want %v (detail %q)", res.Status, tt.want, res.Detail)
			}
			if !strings.Contains(res.Detail, tt.detail) {
				t.Errorf("detail = %q, want it to contain %q", res.Detail, tt.detail)
			}
			if res.Status == Warn && res.Fix == "" {
				t.Error("warning has no fix advice")
			}
		})
	}
}
