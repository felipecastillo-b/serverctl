// Package doctor implements the read-only first-run diagnostics behind
// `serverctl doctor`. Every check only reads: file metadata, the system bus,
// the journal tail and unix sockets. Nothing here writes to the host.
package doctor

import (
	"context"
	"fmt"
	"strings"

	"github.com/felipecastillo-b/serverctl/internal/config"
)

// Status is one check verdict, ordered from best to worst.
type Status int

const (
	// Pass means the capability works.
	Pass Status = iota
	// Warn means an optional module is degraded but the app still runs.
	Warn
	// Fail means the core app cannot work until the problem is fixed.
	Fail
)

// Result is one check's observed outcome. Detail states what was observed;
// Fix states the exact next action when the status is Warn or Fail.
type Result struct {
	Name   string
	Status Status
	Detail string
	Fix    string
}

// Check is one named diagnostic. Run must be read-only.
type Check struct {
	Name string
	Run  func(context.Context) Result
}

// Options carries the values main injects into the default checks.
type Options struct {
	Version        string
	ConfigPath     string
	ValidateConfig func(config.Config) error
}

// Report is the ordered outcome of one doctor run.
type Report struct {
	Version string
	Results []Result
}

// troubleshootingURL is the published first-action guide. It is a stable,
// unambiguous URL on purpose: doctor output is pasted into bug reports and
// terminal scrollback far from the repository, so a relative link would be
// useless there.
const troubleshootingURL = "https://github.com/felipecastillo-b/serverctl/blob/main/docs/troubleshooting.md"

// Run executes every check in order. A nil Run fails its check instead of
// panicking, so one broken check never hides the rest of the report.
func Run(ctx context.Context, version string, checks []Check) Report {
	results := make([]Result, 0, len(checks))
	for _, check := range checks {
		res := Result{
			Name:   check.Name,
			Status: Fail,
			Detail: "check is not implemented",
			Fix:    "report this as a bug",
		}
		if check.Run != nil {
			res = check.Run(ctx)
			res.Name = check.Name
		}
		results = append(results, res)
	}
	return Report{Version: version, Results: results}
}

// Counts returns the number of PASS, WARN and FAIL results.
func (r Report) Counts() (pass, warn, fail int) {
	for _, res := range r.Results {
		switch res.Status {
		case Pass:
			pass++
		case Warn:
			warn++
		case Fail:
			fail++
		}
	}
	return pass, warn, fail
}

// ExitCode is 1 when any check failed, 0 otherwise. Warnings do not fail the
// command: optional modules may be absent on a healthy host.
func (r Report) ExitCode() int {
	if _, _, fail := r.Counts(); fail > 0 {
		return 1
	}
	return 0
}

// Render formats the report as stable plain text, ready to paste into a bug
// report. The order follows the checks; the output never carries ANSI escapes,
// timestamps or host-specific padding.
func (r Report) Render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "serverctl doctor %s\n", r.Version)
	b.WriteString("read-only diagnostics; no changes are made\n\n")

	for _, res := range r.Results {
		fmt.Fprintf(&b, "%-4s  %-10s  %s\n", statusLabel(res.Status), res.Name, res.Detail)
		if res.Fix != "" {
			fmt.Fprintf(&b, "      %-10s  fix: %s\n", "", res.Fix)
		}
	}

	pass, warn, fail := r.Counts()
	fmt.Fprintf(&b, "\ndoctor: %d PASS, %d WARN, %d FAIL\n", pass, warn, fail)
	fmt.Fprintf(&b, "\ndocs: %s\n", troubleshootingURL)
	return b.String()
}

// statusLabel is the fixed four-column label. Unknown statuses fail closed so
// a future status can never render as a pass by accident.
func statusLabel(status Status) string {
	switch status {
	case Pass:
		return "PASS"
	case Warn:
		return "WARN"
	default:
		return "FAIL"
	}
}
