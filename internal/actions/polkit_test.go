package actions

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// TestPreflight pins the advisory preflight contract: root and invalid
// targets never reach polkit, an authorized action stays silent, and an
// unauthorized one yields the exact equivalent command.
func TestPreflight(t *testing.T) {
	tests := []struct {
		name        string
		verb        string
		unit        string
		euid        int
		authorized  bool
		challenge   bool
		checkErr    error
		ssh         bool
		wantCheck   bool
		wantReason  string
		wantCommand string
		wantWarning bool
	}{
		{
			name: "authorized action is silent",
			verb: "restart", unit: "nginx.service", euid: 1000,
			authorized: true, wantCheck: true,
		},
		{
			name: "challenge warns with the restart command",
			verb: "restart", unit: "nginx.service", euid: 1000,
			challenge: true, wantCheck: true, wantWarning: true,
			wantReason:  "interactive authentication",
			wantCommand: "sudo systemctl restart nginx.service",
		},
		{
			name: "denied warns with the start command",
			verb: "start", unit: "nginx.service", euid: 1000,
			wantCheck: true, wantWarning: true,
			wantReason:  "denies",
			wantCommand: "sudo systemctl start nginx.service",
		},
		{
			name: "root skips the check",
			verb: "stop", unit: "nginx.service", euid: 0,
			wantCheck: false,
		},
		{
			name: "invalid unit skips the check",
			verb: "stop", unit: "bad/unit", euid: 1000,
			wantCheck: false,
		},
		{
			name: "shell metacharacters are rejected",
			verb: "stop", unit: "nginx.service; rm -rf /", euid: 1000,
			wantCheck: false,
		},
		{
			name: "unknown verb skips the check",
			verb: "reload", unit: "nginx.service", euid: 1000,
			wantCheck: false,
		},
		{
			name: "check error over SSH falls back to the command",
			verb: "stop", unit: "nginx.service", euid: 1000, ssh: true,
			checkErr: errors.New("polkit unavailable"), wantCheck: true, wantWarning: true,
			wantReason:  "could not check polkit",
			wantCommand: "sudo systemctl stop nginx.service",
		},
		{
			name: "check error without SSH stays silent",
			verb: "stop", unit: "nginx.service", euid: 1000,
			checkErr: errors.New("polkit unavailable"), wantCheck: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("SSH_CONNECTION", "")
			t.Setenv("SSH_TTY", "")
			t.Setenv("SSH_CLIENT", "")
			if tt.ssh {
				t.Setenv("SSH_CONNECTION", "10.0.0.1 22 10.0.0.2 22")
			}

			called := false
			actor := Actor{
				euid: func() int { return tt.euid },
				check: func(_ context.Context, actionID string) (bool, bool, error) {
					called = true
					if actionID != manageUnitsAction {
						t.Errorf("action = %q, want %q", actionID, manageUnitsAction)
					}
					return tt.authorized, tt.challenge, tt.checkErr
				},
			}

			got := actor.Preflight(tt.verb, tt.unit)
			if called != tt.wantCheck {
				t.Fatalf("checker called = %v, want %v", called, tt.wantCheck)
			}
			if !tt.wantWarning {
				if got != nil {
					t.Fatalf("Preflight = %+v, want nil", got)
				}
				return
			}
			if got == nil {
				t.Fatal("Preflight = nil, want a warning")
			}
			if !strings.Contains(got.Reason, tt.wantReason) {
				t.Errorf("Reason = %q, want substring %q", got.Reason, tt.wantReason)
			}
			if got.Command != tt.wantCommand {
				t.Errorf("Command = %q, want %q", got.Command, tt.wantCommand)
			}
		})
	}
}
