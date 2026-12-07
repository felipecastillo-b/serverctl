package doctor

import (
	"os"

	"github.com/felipecastillo-b/serverctl/internal/collectors"
	"github.com/felipecastillo-b/serverctl/internal/config"
)

// DefaultChecks returns the diagnostics behind `serverctl doctor` in report
// order. The core checks run first; later slices append the optional module
// checks.
func DefaultChecks(opts Options) []Check {
	sys := collectors.New("/")
	return []Check{
		systemdCheck(os.Stat, connectSystemd),
		configCheck(opts.ConfigPath, os.Stat, config.Load, opts.ValidateConfig),
		journalCheck(func() (int, error) {
			entries, _, err := sys.Tail("", 1)
			return len(entries), err
		}),
		containersCheck(os.Getenv, os.Getuid(), collectors.ContainerSocketCandidates, os.Stat, dialContainerSocket),
		sensorsCheck(sys.Sensors, hwmonPresent),
		packagesCheck(sys.PackageManager, sys.DistroID),
	}
}
