package doctor

import (
	"os"

	"github.com/felipecastillo-b/serverctl/internal/config"
)

// DefaultChecks returns the diagnostics behind `serverctl doctor` in report
// order. This slice ships the shared report framework and the config check;
// the systemd check and the subcommand land in the next slice.
func DefaultChecks(opts Options) []Check {
	return []Check{
		configCheck(opts.ConfigPath, os.Stat, config.Load, opts.ValidateConfig),
	}
}
