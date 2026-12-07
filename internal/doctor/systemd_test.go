package doctor

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

type fakeSystemdConn struct {
	version string
	err     error
	closed  bool
}

func (f *fakeSystemdConn) GetManagerProperty(string) (string, error) {
	return f.version, f.err
}

func (f *fakeSystemdConn) Close() { f.closed = true }

func TestSystemdCheckTrimsVersionQuotes(t *testing.T) {
	conn := &fakeSystemdConn{version: `"262.2-1-arch"`}

	res := systemdCheck(
		func(string) (os.FileInfo, error) { return nil, nil },
		func(context.Context) (systemdConnection, error) { return conn, nil },
	).Run(context.Background())

	if res.Status != Pass {
		t.Fatalf("status = %v, want Pass", res.Status)
	}
	if strings.Contains(res.Detail, `"`) {
		t.Errorf("detail = %q, want the D-Bus quotes trimmed", res.Detail)
	}
}

func TestSystemdCheck(t *testing.T) {
	tests := []struct {
		name       string
		statErr    error
		connectErr error
		conn       *fakeSystemdConn
		want       Status
		detail     string
		fix        string
	}{
		{
			name:   "systemd version",
			conn:   &fakeSystemdConn{version: "262"},
			want:   Pass,
			detail: "262",
		},
		{
			name:    "not a systemd host",
			statErr: os.ErrNotExist,
			want:    Fail,
			detail:  "systemd is not running",
			fix:     "systemd",
		},
		{
			name:       "system bus unreachable",
			connectErr: errors.New("no system bus"),
			want:       Fail,
			detail:     "no system bus",
			fix:        "D-Bus",
		},
		{
			name:   "version unavailable",
			conn:   &fakeSystemdConn{err: errors.New("no version property")},
			want:   Pass,
			detail: "version unavailable",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stat := func(string) (os.FileInfo, error) { return nil, tt.statErr }
			connect := func(context.Context) (systemdConnection, error) {
				if tt.connectErr != nil {
					return nil, tt.connectErr
				}
				return tt.conn, nil
			}

			res := systemdCheck(stat, connect).Run(context.Background())

			if res.Status != tt.want {
				t.Errorf("status = %v, want %v (detail %q)", res.Status, tt.want, res.Detail)
			}
			if tt.detail != "" && !strings.Contains(res.Detail, tt.detail) {
				t.Errorf("detail = %q, want it to contain %q", res.Detail, tt.detail)
			}
			if tt.fix != "" && !strings.Contains(res.Fix, tt.fix) {
				t.Errorf("fix = %q, want it to contain %q", res.Fix, tt.fix)
			}
			if tt.conn != nil && !tt.conn.closed {
				t.Error("systemd connection was not closed")
			}
		})
	}
}
