package doctor

import (
	"context"
	"strings"
	"testing"

	"github.com/charmbracelet/x/exp/golden"
)

func TestRunKeepsOrderAndNames(t *testing.T) {
	checks := []Check{
		{Name: "first", Run: func(context.Context) Result {
			return Result{Status: Pass, Detail: "ok"}
		}},
		{Name: "second", Run: func(context.Context) Result {
			return Result{Status: Warn, Detail: "warn", Fix: "do it"}
		}},
		{Name: "third", Run: func(context.Context) Result {
			return Result{Status: Fail, Detail: "bad", Fix: "fix it"}
		}},
	}

	report := Run(context.Background(), "v1", checks)

	if len(report.Results) != 3 {
		t.Fatalf("results = %d, want 3", len(report.Results))
	}
	for i, want := range []string{"first", "second", "third"} {
		if report.Results[i].Name != want {
			t.Errorf("results[%d].Name = %q, want %q", i, report.Results[i].Name, want)
		}
	}
	if report.Results[1].Fix != "do it" {
		t.Errorf("results[1].Fix = %q, want %q", report.Results[1].Fix, "do it")
	}
}

func TestRunNilCheckFails(t *testing.T) {
	report := Run(context.Background(), "v1", []Check{{Name: "broken"}})

	if report.Results[0].Status != Fail {
		t.Errorf("status = %v, want Fail", report.Results[0].Status)
	}
	if report.Results[0].Fix == "" {
		t.Error("nil check has no fix advice")
	}
}

func TestCounts(t *testing.T) {
	report := Report{Results: []Result{
		{Status: Pass}, {Status: Warn}, {Status: Fail}, {Status: Pass},
	}}

	pass, warn, fail := report.Counts()
	if pass != 2 || warn != 1 || fail != 1 {
		t.Errorf("counts = %d/%d/%d, want 2/1/1", pass, warn, fail)
	}
}

func TestExitCode(t *testing.T) {
	tests := []struct {
		name    string
		results []Result
		want    int
	}{
		{name: "all pass", results: []Result{{Status: Pass}, {Status: Pass}}, want: 0},
		{name: "warn only", results: []Result{{Status: Pass}, {Status: Warn}}, want: 0},
		{name: "fail", results: []Result{{Status: Warn}, {Status: Fail}}, want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Report{Results: tt.results}).ExitCode(); got != tt.want {
				t.Errorf("ExitCode() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestRenderLinksTroubleshootingDocs(t *testing.T) {
	report := Report{Version: "v0.20.1"}
	const want = "https://github.com/felipecastillo-b/serverctl/blob/main/docs/troubleshooting.md"
	if !strings.Contains(report.Render(), want) {
		t.Errorf("Render() does not link %s: %q", want, report.Render())
	}
}

func TestRenderGolden(t *testing.T) {
	report := Report{
		Version: "v0.19.0",
		Results: []Result{
			{Name: "platform", Status: Pass, Detail: "serverctl v0.19.0, go1.24, linux/amd64, arch, kernel 6.12.1, glibc 2.44"},
			{Name: "systemd", Status: Pass, Detail: "systemd 262 via D-Bus"},
			{Name: "config", Status: Pass, Detail: "no config file; defaults are in use"},
			{Name: "journal", Status: Warn, Detail: "journal tail returned no entries (empty journal or missing permissions)", Fix: "add your user to the systemd-journal group (or adm) and re-login"},
			{Name: "containers", Status: Warn, Detail: "/var/run/docker.sock exists but is not accessible: permission denied", Fix: "add your user to the docker group and re-login"},
		},
	}

	golden.RequireEqual(t, []byte(report.Render()))
}
