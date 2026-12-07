package doctor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

// containersCheck probes the local Docker/Podman unix sockets. It reports a
// missing runtime as PASS (containers are optional) and only warns when a
// socket exists but cannot be used, which is the first-run failure users ask
// about.
func containersCheck(getenv func(string) string, uid int,
	resolve func(func(string) string, int) ([]string, error),
	stat func(string) (os.FileInfo, error),
	dial func(context.Context, string) (net.Conn, error)) Check {
	return Check{Name: "containers", Run: func(ctx context.Context) Result {
		paths, err := resolve(getenv, uid)
		if err != nil {
			// The resolver error can carry the override value, which may
			// embed credentials; report the shape, never the value.
			return Result{
				Status: Warn,
				Detail: "container endpoint override is not a local unix socket",
				Fix:    "unset CONTAINER_HOST/DOCKER_HOST or point it at unix:///path/to.sock",
			}
		}

		var lastPath string
		var lastErr error
		for _, path := range paths {
			if _, err := stat(path); err != nil {
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				return Result{
					Status: Warn,
					Detail: fmt.Sprintf("cannot access %s: %v", path, err),
					Fix:    "check the socket path and its directory permissions",
				}
			}

			conn, err := dial(ctx, path)
			if err == nil {
				if conn != nil {
					_ = conn.Close()
				}
				return Result{Status: Pass, Detail: "container runtime reachable at " + path}
			}
			lastPath, lastErr = path, err
			if isPermissionError(err) {
				return Result{
					Status: Warn,
					Detail: fmt.Sprintf("%s exists but is not accessible: %v", path, err),
					Fix:    containerFix(path),
				}
			}
		}

		if lastErr != nil {
			return Result{
				Status: Warn,
				Detail: fmt.Sprintf("%s exists but did not accept a connection: %v", lastPath, lastErr),
				Fix:    "start the Docker/Podman daemon or remove the stale socket",
			}
		}
		return Result{Status: Pass, Detail: "no Docker or Podman socket found; the Containers screen will be empty"}
	}}
}

// isPermissionError covers the wrapped errors net.Dialer returns for a unix
// socket the user cannot access; the string fallback is a last resort for
// bespoke dialers in tests and unusual kernels.
func isPermissionError(err error) bool {
	return errors.Is(err, os.ErrPermission) ||
		strings.Contains(strings.ToLower(err.Error()), "permission denied")
}

// containerFix names the grant for the socket's runtime. The system Docker
// socket is root-equivalent, so the fix carries that warning; the rootless
// path needs the user service instead of sudo.
func containerFix(path string) string {
	lower := strings.ToLower(path)
	if strings.Contains(lower, "podman") || strings.Contains(path, "/run/user/") {
		return "start the rootless runtime: systemctl --user start podman.socket (or docker.socket); do not use sudo"
	}
	return "add your user to the docker group and re-login: sudo usermod -aG docker $USER (the docker group is root-equivalent; prefer rootless Podman)"
}

// dialContainerSocket is the production dialer: one bounded connection to a
// local unix socket, enough to prove reachability without an HTTP request.
func dialContainerSocket(ctx context.Context, path string) (net.Conn, error) {
	dialer := net.Dialer{Timeout: 2 * time.Second}
	return dialer.DialContext(ctx, "unix", path)
}
