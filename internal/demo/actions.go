package demo

import "github.com/felipecastillo-b/serverctl/internal/actions"

// SimulatedSignal satisfies screens.SignalSender without touching a real
// process: demo actions always report success.
type SimulatedSignal struct{}

// Signal pretends the whitelisted signal was delivered.
func (SimulatedSignal) Signal(int, actions.ProcessSignal) error { return nil }

// SimulatedUnits satisfies core.UnitManager without touching systemd: demo
// lifecycle actions always report success.
type SimulatedUnits struct{}

// Start pretends the unit started.
func (SimulatedUnits) Start(string) error { return nil }

// Stop pretends the unit stopped.
func (SimulatedUnits) Stop(string) error { return nil }

// Restart pretends the unit restarted.
func (SimulatedUnits) Restart(string) error { return nil }
