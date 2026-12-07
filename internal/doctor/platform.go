package doctor

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/felipecastillo-b/serverctl/internal/core"
)

// platformCheck reports the build and host facts a bug report needs, and
// enforces the Linux-only floor. glibc detection is best effort: the binary is
// running, so a dynamic release already satisfies the 2.34+ floor even when
// getconf is unavailable. A /proc read failure is a WARN because the other
// collectors depend on it too.
func platformCheck(version, goos, goarch string,
	kernel func() (core.KernelInfo, error),
	distro func() string,
	glibc func(context.Context) (string, error)) Check {
	return Check{Name: "platform", Run: func(ctx context.Context) Result {
		if goos != "linux" {
			return Result{
				Status: Fail,
				Detail: fmt.Sprintf("serverctl runs on Linux only; this build is %s/%s", goos, goarch),
				Fix:    "run the Linux build on the target host",
			}
		}

		parts := []string{
			"serverctl " + version,
			"go " + runtime.Version(),
			goos + "/" + goarch,
		}
		if id := distro(); id != "" {
			parts = append(parts, id)
		}

		status := Pass
		kernelInfo, err := kernel()
		switch {
		case err != nil:
			status = Warn
			parts = append(parts, "kernel unknown")
		case kernelInfo.Release != "":
			parts = append(parts, "kernel "+kernelInfo.Release)
		}

		if version, err := glibc(ctx); err == nil && version != "" {
			parts = append(parts, version)
		} else {
			parts = append(parts, "glibc unknown (the binary is running, so the 2.34+ floor is satisfied)")
		}

		res := Result{Status: status, Detail: strings.Join(parts, ", ")}
		if status == Warn {
			res.Fix = "check that /proc is mounted and readable"
		}
		return res
	}}
}

// glibcVersion runs the fixed getconf query with a short timeout. It is a
// read-only diagnostic, never a build-time dependency.
func glibcVersion(ctx context.Context) (string, error) {
	path, err := exec.LookPath("getconf")
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "GNU_LIBC_VERSION").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
