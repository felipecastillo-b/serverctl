package doctor

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/coreos/go-systemd/v22/dbus"
)

// systemBusTimeout bounds the system bus connect and property read. A hung
// bus must fail the check, not hang the command.
const systemBusTimeout = 8 * time.Second

// systemdConnection is the slice of the go-systemd connection the check
// needs; tests replace it with a fake.
type systemdConnection interface {
	GetManagerProperty(string) (string, error)
	Close()
}

// systemdCheck proves systemd is running and reachable over the system bus,
// then reports its version. On a non-systemd host /run/systemd/system is
// missing, which is the first-run failure the check exists to explain.
func systemdCheck(stat func(string) (os.FileInfo, error),
	connect func(context.Context) (systemdConnection, error)) Check {
	return Check{Name: "systemd", Run: func(ctx context.Context) Result {
		if _, err := stat("/run/systemd/system"); err != nil {
			return Result{
				Status: Fail,
				Detail: "systemd is not running (/run/systemd/system is missing)",
				Fix:    "serverctl requires a systemd host; start systemd or run the command on the target host",
			}
		}

		version, reachable, err := systemdVersion(ctx, connect)
		if !reachable {
			return Result{
				Status: Fail,
				Detail: fmt.Sprintf("system D-Bus is unreachable: %v", err),
				Fix:    "check `systemctl status dbus` and /run/dbus/system_bus_socket; serverctl reads systemd over D-Bus",
			}
		}
		if err != nil {
			return Result{
				Status: Pass,
				Detail: fmt.Sprintf("system D-Bus reachable; systemd version unavailable: %v", err),
			}
		}
		version = strings.Trim(version, `"`)
		if version == "" {
			return Result{Status: Pass, Detail: "system D-Bus reachable; systemd version unavailable"}
		}
		return Result{Status: Pass, Detail: "systemd " + version + " via D-Bus"}
	}}
}

// systemdVersion connects with the shared timeout and reads the manager
// property. The property read has no context-aware variant in go-systemd, so
// the goroutine plus select keeps a wedged bus from blocking the command; the
// one abandoned goroutine is harmless in a CLI that is about to exit.
func systemdVersion(ctx context.Context,
	connect func(context.Context) (systemdConnection, error)) (version string, reachable bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, systemBusTimeout)
	defer cancel()

	conn, err := connect(ctx)
	if err != nil {
		return "", false, err
	}
	defer conn.Close()

	type result struct {
		version string
		err     error
	}
	done := make(chan result, 1)
	go func() {
		version, err := conn.GetManagerProperty("Version")
		done <- result{version: version, err: err}
	}()

	select {
	case res := <-done:
		return res.version, true, res.err
	case <-ctx.Done():
		return "", true, ctx.Err()
	}
}

// connectSystemd is the production dialer. The connection's lifetime is the
// check; Close releases both the system and signal buses.
func connectSystemd(ctx context.Context) (systemdConnection, error) {
	return dbus.NewSystemConnectionContext(ctx)
}
