package doctor

import (
	"context"
)

// packagesCheck reports the detected package manager without counting
// packages: detection is a few root-prefixed file stats, while a count walks
// the database (or runs rpm -qa). A missing manager is a WARN because only the
// Packages screen degrades.
func packagesCheck(manager func() (string, error), distro func() string) Check {
	return Check{Name: "packages", Run: func(context.Context) Result {
		name, err := manager()
		if err != nil {
			return Result{
				Status: Warn,
				Detail: "no supported package manager detected (pacman, dpkg, rpm)",
				Fix:    "the Packages screen will show an error; install one of the supported managers or ignore that screen",
			}
		}

		detail := name
		if id := distro(); id != "" {
			detail += " on " + id
		}
		return Result{Status: Pass, Detail: detail + " package manager detected"}
	}}
}
