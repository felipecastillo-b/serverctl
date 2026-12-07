package doctor

import (
	"os"
	"runtime"

	"github.com/felipecastillo-b/serverctl/internal/collectors"
	"github.com/felipecastillo-b/serverctl/internal/config"
)

// DefaultChecks returns the diagnostics behind `serverctl doctor` in report
// order: platform facts first, the core startup checks next, and the optional
// module checks last.
func DefaultChecks(opts Options) []Check {
	sys := collectors.New("/")
	return []Check{
		platformCheck(opts.Version, runtime.GOOS, runtime.GOARCH, sys.Kernel, sys.DistroID, glibcVersion),
		systemdCheck(os.Stat, connectSystemd),
		configCheck(opts.ConfigPath, os.Stat, config.Load, opts.ValidateConfig),
		journalCheck(func() (int, error) {
			entries, _, err := sys.Tail("", 1)
			return len(entries), err
		}),
		containersCheck(os.Getenv, os.Getuid(), collectors.ContainerSocketCandidates, os.Stat, dialContainerSocket),
		sensorsCheck(sys.Sensors, hwmonPresent),
		packagesCheck(sys.PackageManager, sys.DistroID),
		terminalCheck(os.Getenv, runCommand),
	}
}
