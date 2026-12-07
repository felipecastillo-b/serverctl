package doctor

import (
	"context"
	"fmt"
)

// journalFix is the exact next action for an unreadable journal. Membership
// in systemd-journal (or the distro's adm group) is the common grant; ACLs
// such as Arch's wheel access are already honored by the real read below.
const journalFix = "add your user to the systemd-journal group (or adm) and re-login: sudo usermod -aG systemd-journal $USER"

// journalCheck performs a real tail read. Zero entries is reported as WARN
// because sdjournal can open an unreadable journal successfully and return no
// entries: "empty" and "no permission" are indistinguishable from a single
// read, and a false PASS would be worse than an honest warning.
func journalCheck(read func() (int, error)) Check {
	return Check{Name: "journal", Run: func(context.Context) Result {
		entries, err := read()
		if err != nil {
			return Result{
				Status: Warn,
				Detail: fmt.Sprintf("journal read failed: %v", err),
				Fix:    journalFix,
			}
		}
		if entries == 0 {
			return Result{
				Status: Warn,
				Detail: "journal tail returned no entries (empty journal or missing permissions)",
				Fix:    journalFix,
			}
		}
		return Result{Status: Pass, Detail: "journal readable (latest entry available)"}
	}}
}
