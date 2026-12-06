package screens

import (
	"time"

	"github.com/felipecastillo-b/serverctl/internal/actions"
	"github.com/felipecastillo-b/serverctl/internal/collectors"
	"github.com/felipecastillo-b/serverctl/internal/core"
)

// AuditRecorder is the screens' sink for the modal states the action backend
// cannot see: the confirmed and denied decisions. Production points it at
// actions.Record; demo mode injects a no-op so simulated actions never touch
// the real audit log (ARCHITECTURE.md §7).
type AuditRecorder func(action, target, result, detail string) error

// DashboardSource is the dashboard screen's read port: the fast system
// snapshot plus the slow attention sources. collectors.System implements it;
// internal/demo provides a deterministic alternative for --demo. The port
// lives here instead of core because the CPU sample types are collector
// implementation details, and screens already owns the SignalSender port.
type DashboardSource interface {
	Hostname() (string, error)
	Kernel() (core.KernelInfo, error)
	CPUStats() (collectors.CPUSample, []collectors.CPUSample, error)
	CPUModel() (string, error)
	Memory() (core.MemoryInfo, error)
	LoadAvg() (core.LoadAvg, error)
	Uptime() (time.Duration, error)
	Sensors() ([]core.SensorReading, error)
	LoadedUnits() ([]core.Service, error)
	Filesystems() ([]core.Partition, error)
	Attempts() ([]core.SSHAttempt, error)
}

// ProcessSource is the processes screen's read port. collectors.System
// implements it; internal/demo provides a deterministic alternative.
type ProcessSource interface {
	Processes() ([]core.Process, error)
	CPUStats() (collectors.CPUSample, []collectors.CPUSample, error)
}

// Sources bundles every read port and action adapter the screen registry
// consumes. All is the single injection point: the live app builds it from
// collectors.System and actions.Actor, while --demo builds it from
// internal/demo. The other screens keep their existing core ports.
type Sources struct {
	Dashboard  DashboardSource
	Processes  ProcessSource
	Services   core.UnitLister
	Journal    core.JournalReader
	Storage    core.StorageLister
	Net        core.NetLister
	Sockets    core.SocketLister
	Packages   core.PackageCounter
	Sessions   core.SessionLister
	Attempts   core.SSHAttemptLister
	Containers core.ContainerLister

	// Signal dispatches process signals for the Processes screen. Units
	// dispatches the three whitelisted lifecycle verbs for Services.
	Signal SignalSender
	Units  core.UnitManager

	// Audit records the screen-owned modal decisions. Nil falls back to
	// actions.Record in All.
	Audit AuditRecorder

	// Copy writes plain text to the clipboard. Nil falls back to the
	// OSC52 default in All and in the app root.
	Copy Copier

	// Now is the clock shared by the demo-sensitive screens (dashboard
	// attention recency and container uptime). Nil falls back to
	// time.Now in All.
	Now func() time.Time
}

// SourcesFromSystem wires the live adapters: collectors.System for reads,
// actions.Actor for mutations, actions.Record for audit, and the wall clock.
func SourcesFromSystem(sys collectors.System) Sources {
	actor := actions.Actor{}
	return Sources{
		Dashboard:  sys,
		Processes:  sys,
		Services:   collectors.NewUnitCache(sys),
		Journal:    sys,
		Storage:    sys,
		Net:        sys,
		Sockets:    sys,
		Packages:   sys,
		Sessions:   sys,
		Attempts:   sys,
		Containers: sys,
		Signal:     actor,
		Units:      actor,
		Audit:      actions.Record,
		Copy:       DefaultCopier,
		Now:        time.Now,
	}
}

// Compile-time proof that the live adapter still satisfies the screen-local
// ports after the dashboard/processes decoupling.
var (
	_ DashboardSource = collectors.System{}
	_ ProcessSource   = collectors.System{}
)
