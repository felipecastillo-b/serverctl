package doctor

import (
	"os"

	"github.com/felipecastillo-b/serverctl/internal/config"
)

// DefaultChecks returns the diagnostics behind `serverctl doctor` in report
// order. The core checks run first; later slices append the optional module
// checks.
func DefaultChecks(opts Options) []Check {
	return []Check{
		systemdCheck(os.Stat, connectSystemd),
		configCheck(opts.ConfigPath, os.Stat, config.Load, opts.ValidateConfig),
	}
}
