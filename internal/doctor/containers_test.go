package doctor

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
)

func TestContainersCheck(t *testing.T) {
	permission := &net.OpError{Op: "dial", Net: "unix", Err: os.ErrPermission}
	refused := errors.New("connect: connection refused")

	tests := []struct {
		name    string
		resolve func(func(string) string, int) ([]string, error)
		stat    func(string) (os.FileInfo, error)
		dial    func(context.Context, string) (net.Conn, error)
		want    Status
		detail  string
		fix     string
		secret  string
	}{
		{
			name: "no socket",
			resolve: func(func(string) string, int) ([]string, error) {
				return []string{"/var/run/docker.sock"}, nil
			},
			stat:   func(string) (os.FileInfo, error) { return nil, os.ErrNotExist },
			want:   Pass,
			detail: "no Docker or Podman socket",
		},
		{
			name: "reachable",
			resolve: func(func(string) string, int) ([]string, error) {
				return []string{"/var/run/docker.sock"}, nil
			},
			stat: func(string) (os.FileInfo, error) { return nil, nil },
			dial: func(context.Context, string) (net.Conn, error) {
				server, client := net.Pipe()
				t.Cleanup(func() { _ = server.Close() })
				return client, nil
			},
			want:   Pass,
			detail: "/var/run/docker.sock",
		},
		{
			name: "permission denied",
			resolve: func(func(string) string, int) ([]string, error) {
				return []string{"/var/run/docker.sock"}, nil
			},
			stat:   func(string) (os.FileInfo, error) { return nil, nil },
			dial:   func(context.Context, string) (net.Conn, error) { return nil, permission },
			want:   Warn,
			detail: "not accessible",
			fix:    "docker group",
		},
		{
			name: "rootless permission denied",
			resolve: func(func(string) string, int) ([]string, error) {
				return []string{"/run/user/1000/podman/podman.sock"}, nil
			},
			stat:   func(string) (os.FileInfo, error) { return nil, nil },
			dial:   func(context.Context, string) (net.Conn, error) { return nil, permission },
			want:   Warn,
			detail: "not accessible",
			fix:    "systemctl --user",
		},
		{
			name: "daemon not listening",
			resolve: func(func(string) string, int) ([]string, error) {
				return []string{"/var/run/docker.sock"}, nil
			},
			stat:   func(string) (os.FileInfo, error) { return nil, nil },
			dial:   func(context.Context, string) (net.Conn, error) { return nil, refused },
			want:   Warn,
			detail: "did not accept a connection",
			fix:    "start the Docker/Podman daemon",
		},
		{
			name: "endpoint override rejected without echoing it",
			resolve: func(func(string) string, int) ([]string, error) {
				return nil, errors.New("tcp://user:secret@host:2375")
			},
			want:   Warn,
			detail: "not a local unix socket",
			fix:    "unset CONTAINER_HOST/DOCKER_HOST",
			secret: "secret",
		},
		{
			name: "socket stat denied",
			resolve: func(func(string) string, int) ([]string, error) {
				return []string{"/var/run/docker.sock"}, nil
			},
			stat:   func(string) (os.FileInfo, error) { return nil, os.ErrPermission },
			want:   Warn,
			detail: "cannot access",
			fix:    "permissions",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := containersCheck(
				func(string) string { return "" },
				1000,
				tt.resolve,
				tt.stat,
				tt.dial,
			).Run(context.Background())

			if res.Status != tt.want {
				t.Errorf("status = %v, want %v (detail %q)", res.Status, tt.want, res.Detail)
			}
			if tt.detail != "" && !strings.Contains(res.Detail, tt.detail) {
				t.Errorf("detail = %q, want it to contain %q", res.Detail, tt.detail)
			}
			if tt.fix != "" && !strings.Contains(res.Fix, tt.fix) {
				t.Errorf("fix = %q, want it to contain %q", res.Fix, tt.fix)
			}
			if tt.secret != "" {
				if strings.Contains(res.Detail, tt.secret) || strings.Contains(res.Fix, tt.secret) {
					t.Errorf("result leaks %q: detail %q fix %q", tt.secret, res.Detail, res.Fix)
				}
			}
		})
	}
}
