package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/felipecastillo-b/serverctl/internal/core"
)

func TestPlatformCheck(t *testing.T) {
	tests := []struct {
		name   string
		goos   string
		kernel func() (core.KernelInfo, error)
		distro func() string
		glibc  func(context.Context) (string, error)
		want   Status
		detail string
		fix    string
	}{
		{
			name:   "linux host",
			goos:   "linux",
			kernel: func() (core.KernelInfo, error) { return core.KernelInfo{Release: "6.12.1"}, nil },
			distro: func() string { return "arch" },
			glibc:  func(context.Context) (string, error) { return "glibc 2.44", nil },
			want:   Pass,
			detail: "serverctl v1, go",
		},
		{
			name:   "non linux host",
			goos:   "darwin",
			kernel: func() (core.KernelInfo, error) { return core.KernelInfo{}, nil },
			distro: func() string { return "" },
			glibc:  func(context.Context) (string, error) { return "", nil },
			want:   Fail,
			detail: "Linux only",
			fix:    "Linux build",
		},
		{
			name:   "kernel unreadable",
			goos:   "linux",
			kernel: func() (core.KernelInfo, error) { return core.KernelInfo{}, errors.New("read proc: denied") },
			distro: func() string { return "debian" },
			glibc:  func(context.Context) (string, error) { return "glibc 2.36", nil },
			want:   Warn,
			detail: "kernel unknown",
		},
		{
			name:   "glibc detection unavailable",
			goos:   "linux",
			kernel: func() (core.KernelInfo, error) { return core.KernelInfo{Release: "6.1.0"}, nil },
			distro: func() string { return "ubuntu" },
			glibc:  func(context.Context) (string, error) { return "", errors.New("getconf missing") },
			want:   Pass,
			detail: "glibc unknown",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := platformCheck("v1", tt.goos, "amd64", tt.kernel, tt.distro, tt.glibc).
				Run(context.Background())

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

func TestPlatformCheckIncludesFacts(t *testing.T) {
	res := platformCheck(
		"v0.19.0",
		"linux",
		"arm64",
		func() (core.KernelInfo, error) { return core.KernelInfo{Release: "6.12.1"}, nil },
		func() string { return "arch" },
		func(context.Context) (string, error) { return "glibc 2.44", nil },
	).Run(context.Background())

	for _, want := range []string{"serverctl v0.19.0", "linux/arm64", "arch", "kernel 6.12.1", "glibc 2.44"} {
		if !strings.Contains(res.Detail, want) {
			t.Errorf("detail = %q, want it to contain %q", res.Detail, want)
		}
	}
}
