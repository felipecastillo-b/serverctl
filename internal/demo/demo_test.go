package demo

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/felipecastillo-b/serverctl/internal/actions"
	"github.com/felipecastillo-b/serverctl/internal/core"
)

func TestSourcesAreDeterministic(t *testing.T) {
	first, second := Sources(), Sources()

	firstHost, _ := first.Dashboard.Hostname()
	secondHost, _ := second.Dashboard.Hostname()
	if firstHost != secondHost {
		t.Fatalf("hostname = %q vs %q", firstHost, secondHost)
	}
	firstKernel, _ := first.Dashboard.Kernel()
	secondKernel, _ := second.Dashboard.Kernel()
	if !reflect.DeepEqual(firstKernel, secondKernel) {
		t.Fatalf("kernel = %+v vs %+v", firstKernel, secondKernel)
	}
	firstMemory, _ := first.Dashboard.Memory()
	secondMemory, _ := second.Dashboard.Memory()
	if !reflect.DeepEqual(firstMemory, secondMemory) {
		t.Fatalf("memory = %+v vs %+v", firstMemory, secondMemory)
	}
	firstSensors, _ := first.Dashboard.Sensors()
	secondSensors, _ := second.Dashboard.Sensors()
	if !reflect.DeepEqual(firstSensors, secondSensors) {
		t.Fatalf("sensors = %+v vs %+v", firstSensors, secondSensors)
	}

	for round := 0; round < 3; round++ {
		firstAgg, firstPer, _ := first.Dashboard.CPUStats()
		secondAgg, secondPer, _ := second.Dashboard.CPUStats()
		if !reflect.DeepEqual(firstAgg, secondAgg) || !reflect.DeepEqual(firstPer, secondPer) {
			t.Fatalf("round %d cpu samples differ: %+v/%+v vs %+v/%+v",
				round, firstAgg, firstPer, secondAgg, secondPer)
		}
	}
}

func TestDashboardDataIsPlausible(t *testing.T) {
	sources := Sources()
	host, _ := sources.Dashboard.Hostname()
	if host != Hostname {
		t.Errorf("hostname = %q, want %q", host, Hostname)
	}
	_, per, _ := sources.Dashboard.CPUStats()
	if len(per) != len(coreBusy) {
		t.Errorf("per-core samples = %d, want %d", len(per), len(coreBusy))
	}
	sensors, _ := sources.Dashboard.Sensors()
	if len(sensors) == 0 {
		t.Error("demo sensors must not be empty")
	}
}

func TestAttentionFixturesAreActionable(t *testing.T) {
	sources := Sources()
	units, _ := sources.Dashboard.LoadedUnits()
	failed := 0
	for _, unit := range units {
		if unit.Active == "failed" && len(unit.Name) > len(".service") &&
			unit.Name[len(unit.Name)-len(".service"):] == ".service" {
			failed++
		}
	}
	if failed == 0 {
		t.Error("demo attention needs at least one failed .service unit")
	}

	filesystems, _ := sources.Dashboard.Filesystems()
	full := false
	for _, fs := range filesystems {
		if fs.UsedPct >= 85 {
			full = true
		}
	}
	if !full {
		t.Error("demo attention needs at least one filesystem at or above 85%")
	}

	attempts, _ := sources.Dashboard.Attempts()
	recentFailed := 0
	for _, attempt := range attempts {
		if !attempt.Success && Now.Sub(attempt.Time) <= 24*time.Hour {
			recentFailed++
		}
	}
	if recentFailed == 0 {
		t.Error("demo attention needs at least one recent failed SSH attempt")
	}
}

func TestProcessSequenceAdvances(t *testing.T) {
	sources := Sources()
	first, _ := sources.Processes.Processes()
	second, _ := sources.Processes.Processes()
	if len(first) != len(second) || len(first) == 0 {
		t.Fatalf("process listing lengths = %d and %d", len(first), len(second))
	}
	for i := range first {
		if first[i].PID != second[i].PID || first[i].Name != second[i].Name {
			t.Fatalf("row %d identity changed: %+v vs %+v", i, first[i], second[i])
		}
		if first[i].Jiffies > 0 && second[i].Jiffies <= first[i].Jiffies {
			t.Errorf("process %d jiffies did not advance: %d -> %d",
				first[i].PID, first[i].Jiffies, second[i].Jiffies)
		}
	}
}

func TestJournalCursors(t *testing.T) {
	sources := Sources()

	tail, cursor, err := sources.Journal.Tail("", 3)
	if err != nil {
		t.Fatalf("tail: %v", err)
	}
	if len(tail) != 3 {
		t.Fatalf("tail entries = %d, want 3", len(tail))
	}
	after, next, err := sources.Journal.After("", cursor, 10)
	if err != nil {
		t.Fatalf("after head: %v", err)
	}
	if len(after) != 0 || next != cursor {
		t.Fatalf("after head = %d entries cursor %q, want empty %q", len(after), next, cursor)
	}

	oldCursor := journalCursor(5)
	afterOld, moved, err := sources.Journal.After("", oldCursor, 10)
	if err != nil {
		t.Fatalf("after old cursor: %v", err)
	}
	if len(afterOld) != len(demoJournal)-6 || moved == oldCursor {
		t.Fatalf("after old cursor = %d entries, cursor %q (old %q)", len(afterOld), moved, oldCursor)
	}

	if _, _, err := sources.Journal.After("", "not-a-cursor", 1); !errors.Is(err, core.ErrStaleCursor) {
		t.Fatalf("stale cursor error = %v, want core.ErrStaleCursor", err)
	}

	sshd, _, err := sources.Journal.Tail("sshd.service", 10)
	if err != nil {
		t.Fatalf("sshd tail: %v", err)
	}
	for _, entry := range sshd {
		if entry.Unit != "sshd.service" {
			t.Errorf("filtered tail contains unit %q", entry.Unit)
		}
	}
}

func TestReadPortsReturnCopies(t *testing.T) {
	sources := Sources()

	units, _ := sources.Services.Units()
	units[0].Name = "mutated.service"
	reloaded, _ := sources.Services.Units()
	if reloaded[0].Name == "mutated.service" {
		t.Error("Units must return a copy")
	}

	disks, _ := sources.Storage.Disks()
	disks[0].Partitions[0].Device = "mutated"
	reloadedDisks, _ := sources.Storage.Disks()
	if reloadedDisks[0].Partitions[0].Device == "mutated" {
		t.Error("Disks must deep-copy partitions")
	}

	containers, _ := sources.Containers.Containers()
	containers.Containers[0].Name = "mutated"
	reloadedContainers, _ := sources.Containers.Containers()
	if reloadedContainers.Containers[0].Name == "mutated" {
		t.Error("Containers must return a copy")
	}
}

func TestFixedClockAndFakeActions(t *testing.T) {
	sources := Sources()
	if got := sources.Now(); !got.Equal(Now) {
		t.Fatalf("Now() = %v, want %v", got, Now)
	}
	if err := sources.Signal.Signal(1701, actions.SignalTerm); err != nil {
		t.Errorf("simulated signal: %v", err)
	}
	if err := sources.Units.Start("nginx.service"); err != nil {
		t.Errorf("simulated start: %v", err)
	}
	if err := sources.Units.Stop("nginx.service"); err != nil {
		t.Errorf("simulated stop: %v", err)
	}
	if err := sources.Units.Restart("nginx.service"); err != nil {
		t.Errorf("simulated restart: %v", err)
	}
	if err := sources.Audit("process.signal", "pid 1701 (node)", "confirmed", ""); err != nil {
		t.Errorf("demo audit sink: %v", err)
	}
	if sources.Copy == nil {
		t.Error("demo mode must inject a no-op clipboard sink")
	} else {
		sources.Copy("demo detail")
	}
}

func TestSimulatedLifecycleUpdatesListings(t *testing.T) {
	sources := Sources()

	unit := func(units []core.Service, name string) core.Service {
		t.Helper()
		for _, u := range units {
			if u.Name == name {
				return u
			}
		}
		t.Fatalf("unit %q missing from listing", name)
		return core.Service{}
	}
	failed := func(units []core.Service) int {
		n := 0
		for _, u := range units {
			if u.Active == "failed" && strings.HasSuffix(u.Name, ".service") {
				n++
			}
		}
		return n
	}
	assertFail2ban := func(wantActive, wantSub string) {
		t.Helper()
		for _, listing := range []struct {
			name  string
			units func() ([]core.Service, error)
		}{
			{"services", sources.Services.Units},
			{"attention", sources.Dashboard.LoadedUnits},
		} {
			units, err := listing.units()
			if err != nil {
				t.Fatalf("%s listing: %v", listing.name, err)
			}
			got := unit(units, "fail2ban.service")
			if got.Active != wantActive || got.Sub != wantSub {
				t.Errorf("%s listing state = %s/%s, want %s/%s",
					listing.name, got.Active, got.Sub, wantActive, wantSub)
			}
		}
	}

	units, _ := sources.Dashboard.LoadedUnits()
	before := failed(units)
	if before == 0 {
		t.Fatal("demo attention needs failed units before the simulated action")
	}
	assertFail2ban("failed", "failed")

	if err := sources.Units.Restart("fail2ban.service"); err != nil {
		t.Fatalf("simulated restart: %v", err)
	}
	assertFail2ban("active", "running")
	units, _ = sources.Dashboard.LoadedUnits()
	if after := failed(units); after != before-1 {
		t.Errorf("failed units after restart = %d, want %d", after, before-1)
	}

	if err := sources.Units.Stop("fail2ban.service"); err != nil {
		t.Fatalf("simulated stop: %v", err)
	}
	assertFail2ban("inactive", "dead")

	if err := sources.Units.Start("fail2ban.service"); err != nil {
		t.Fatalf("simulated start: %v", err)
	}
	assertFail2ban("active", "running")
}

// TestSimulatedLifecycleIsPerSources pins the independence contract: two
// Sources never share the simulated state, so a demo action can never leak
// between screens or recordings.
func TestSimulatedLifecycleIsPerSources(t *testing.T) {
	first, second := Sources(), Sources()
	if err := first.Units.Restart("fail2ban.service"); err != nil {
		t.Fatalf("simulated restart: %v", err)
	}
	units, _ := second.Services.Units()
	for _, unit := range units {
		if unit.Name == "fail2ban.service" {
			if unit.Active != "failed" {
				t.Errorf("second Sources state = %s, want failed", unit.Active)
			}
			return
		}
	}
	t.Fatal("fail2ban.service missing from the second listing")
}

func TestNetworkCountersAdvance(t *testing.T) {
	sources := Sources()
	first, _ := sources.Net.Interfaces()
	second, _ := sources.Net.Interfaces()
	if len(first) != len(second) || len(first) == 0 {
		t.Fatalf("interface lengths = %d and %d", len(first), len(second))
	}
	for i := range first {
		if second[i].Rx <= first[i].Rx || second[i].Tx <= first[i].Tx {
			t.Errorf("interface %s counters did not advance: %d/%d -> %d/%d",
				first[i].Name, first[i].Rx, first[i].Tx, second[i].Rx, second[i].Tx)
		}
	}
}

func TestPackagesSessionsAndContainers(t *testing.T) {
	sources := Sources()
	count, _ := sources.Packages.Count()
	if count.Installed <= 0 || count.Manager != "pacman" {
		t.Errorf("package count = %+v", count)
	}
	sessions, _ := sources.Sessions.Sessions()
	if len(sessions) == 0 {
		t.Error("demo sessions must not be empty")
	}
	attempts, _ := sources.Attempts.Attempts()
	if len(attempts) == 0 {
		t.Error("demo attempts must not be empty")
	}
	containers, _ := sources.Containers.Containers()
	if containers.Runtime != "docker" || len(containers.Containers) == 0 {
		t.Errorf("container list = %+v", containers)
	}
}
