package demo

import (
	"sync"

	"github.com/felipecastillo-b/serverctl/internal/actions"
	"github.com/felipecastillo-b/serverctl/internal/core"
)

// SimulatedSignal satisfies screens.SignalSender without touching a real
// process: demo actions always report success.
type SimulatedSignal struct{}

// Signal pretends the whitelisted signal was delivered.
func (SimulatedSignal) Signal(int, actions.ProcessSignal) error { return nil }

// unitState is demo mode's simulated systemd state. Simulated lifecycle
// actions write it and every unit listing reads it, so a restart recorded by
// a demo shows the unit turning active on the next collection instead of
// leaving the static fixture untouched. It is safe for concurrent use:
// actions run in tea.Cmd goroutines while the UI reads listings.
type unitState struct {
	mu      sync.Mutex
	changed map[string]unitStatus
}

// unitStatus is the active/sub pair a simulated action writes.
type unitStatus struct {
	active string
	sub    string
}

// newUnitState returns an empty simulated systemd state.
func newUnitState() *unitState {
	return &unitState{changed: make(map[string]unitStatus)}
}

// set records the state unit reached after a simulated lifecycle action.
func (s *unitState) set(unit string, status unitStatus) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.changed[unit] = status
}

// apply overlays the simulated states on a listing. The caller owns the
// slice, so the shared fixtures are never mutated.
func (s *unitState) apply(units []core.Service) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range units {
		status, ok := s.changed[units[i].Name]
		if !ok {
			continue
		}
		units[i].Active = status.active
		units[i].Sub = status.sub
	}
}

// SimulatedUnits satisfies core.UnitManager without touching systemd: demo
// lifecycle actions always report success and update the simulated state the
// listings read.
type SimulatedUnits struct{ state *unitState }

// Start pretends the unit started and marks it active.
func (u SimulatedUnits) Start(name string) error {
	u.mark(name, unitStatus{active: "active", sub: "running"})
	return nil
}

// Stop pretends the unit stopped and marks it inactive.
func (u SimulatedUnits) Stop(name string) error {
	u.mark(name, unitStatus{active: "inactive", sub: "dead"})
	return nil
}

// Restart pretends the unit restarted and marks it active.
func (u SimulatedUnits) Restart(name string) error {
	u.mark(name, unitStatus{active: "active", sub: "running"})
	return nil
}

// mark writes one simulated outcome. A zero-value SimulatedUnits (no shared
// state) still reports success, matching the "actions always succeed" demo
// contract.
func (u SimulatedUnits) mark(name string, status unitStatus) {
	if u.state == nil {
		return
	}
	u.state.set(name, status)
}
