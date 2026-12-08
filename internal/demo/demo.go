// Package demo provides deterministic, host-independent data for
// serverctl's --demo mode. It implements the screen source interfaces and
// the core read ports without touching /proc, /sys, D-Bus, the journal, the
// filesystem, unix sockets or the audit log. Actions in demo mode are
// simulated: they return success and never reach actions.Actor.
package demo

import (
	"time"

	"github.com/felipecastillo-b/serverctl/internal/core"
	"github.com/felipecastillo-b/serverctl/internal/ui/screens"
)

// Identity is the fixed user@host label demo mode renders.
const Identity = "demo@serverctl-demo"

// Now is the fixed demo clock. Every timestamp in the fixtures is anchored
// to it, so renders are reproducible across runs and hosts.
var Now = time.Date(2026, 12, 4, 14, 32, 0, 0, time.UTC)

// Sources returns a fresh set of demo adapters. Each call owns its CPU,
// process and network sequence counters, so two Sources never share state.
func Sources() screens.Sources {
	base := &base{units: newUnitState()}
	return screens.Sources{
		Dashboard:  &dashboardSource{base: base},
		Processes:  &processSource{},
		Services:   base,
		Journal:    base,
		Storage:    base,
		Net:        base,
		Sockets:    base,
		Packages:   base,
		Sessions:   base,
		Attempts:   base,
		Containers: base,
		Signal:     SimulatedSignal{},
		Units:      SimulatedUnits{state: base.units},
		Audit:      NoopAudit,
		Copy:       NoopCopy,
		Now:        func() time.Time { return Now },
	}
}

// NoopAudit is the demo audit sink: simulated actions never write the real
// audit log.
func NoopAudit(string, string, string, string) error { return nil }

// NoopCopy is the demo clipboard sink: a copied detail shows its transient
// note without emitting an OSC52 sequence to the recording terminal or the
// user's clipboard.
func NoopCopy(string) {}

// base implements the static read ports shared by several screens: the
// service listing and attention sources, the journal tail, storage, network
// sockets, packages, users and containers.
type base struct {
	netTick int
	units   *unitState
}

// dashboardSource implements screens.DashboardSource over base's static
// listings plus its own CPU sample sequence.
type dashboardSource struct {
	*base
	tick int
}

// processSource implements screens.ProcessSource with an independent CPU
// sample sequence and per-process jiffy counters that advance every round.
type processSource struct {
	tick  int
	total uint64
}

// Compile-time proof that the demo adapters satisfy the ports they replace.
var (
	_ screens.DashboardSource = (*dashboardSource)(nil)
	_ screens.ProcessSource   = (*processSource)(nil)
	_ core.UnitLister         = (*base)(nil)
	_ core.JournalReader      = (*base)(nil)
	_ core.StorageLister      = (*base)(nil)
	_ core.NetLister          = (*base)(nil)
	_ core.SocketLister       = (*base)(nil)
	_ core.PackageCounter     = (*base)(nil)
	_ core.SessionLister      = (*base)(nil)
	_ core.SSHAttemptLister   = (*base)(nil)
	_ core.ContainerLister    = (*base)(nil)
	_ screens.SignalSender    = SimulatedSignal{}
	_ core.UnitManager        = SimulatedUnits{}
)
