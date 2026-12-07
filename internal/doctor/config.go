package doctor

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/felipecastillo-b/serverctl/internal/config"
)

// configCheck reports whether the config file the TUI will load is readable
// and valid, including the keybinding overrides main validates before the
// alternate screen. A missing file is healthy: Load falls back to defaults.
func configCheck(path string, stat func(string) (os.FileInfo, error),
	load func(string) (config.Config, error), validate func(config.Config) error) Check {
	return Check{Name: "config", Run: func(context.Context) Result {
		if _, err := stat(path); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return Result{Status: Pass, Detail: "no config file at " + path + "; defaults are in use"}
			}
			return Result{
				Status: Fail,
				Detail: fmt.Sprintf("cannot access %s: %v", path, err),
				Fix:    "fix the file permissions or pass --config with a readable path",
			}
		}

		cfg, err := load(path)
		if err != nil {
			return Result{
				Status: Fail,
				Detail: err.Error(),
				Fix:    fmt.Sprintf("fix %s or remove it to use the defaults", path),
			}
		}
		if validate != nil {
			if err := validate(cfg); err != nil {
				return Result{
					Status: Fail,
					Detail: err.Error(),
					Fix:    fmt.Sprintf("fix %s; see the Configuration section in the README", path),
				}
			}
		}
		return Result{Status: Pass, Detail: "valid config at " + path}
	}}
}
