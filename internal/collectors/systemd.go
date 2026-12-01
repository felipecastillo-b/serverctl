package collectors

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-systemd/v22/dbus"

	"github.com/felipecastillo-b/serverctl/internal/core"
)

// systemBusTimeout bounds one system-bus connection and its listing
// calls. A hung system bus must degrade the Services screen and the
// attention round with an error instead of blocking them indefinitely.
const systemBusTimeout = 8 * time.Second

// defaultUnitFilesTTL is how long the Services screen reuses the
// ListUnitFiles metadata. That call makes systemd scan every unit file
// on disk and is orders of magnitude more expensive than ListUnits, while
// enablement state changes rarely; live unit state still refreshes on
// every round.
const defaultUnitFilesTTL = 5 * time.Minute

// requireLive refuses fixture-rooted Systems. D-Bus has no root-prefix
// fixtures — the collectors.New("testdata") trick cannot work for a
// bus — so a System that is not live refuses instead of guessing where
// units would come from.
func (s System) requireLive() error {
	if !s.IsLive() {
		return fmt.Errorf("collectors: systemd units require the live system bus: System is rooted at %q", s.root)
	}
	return nil
}

// LoadedUnits lists the units systemd has loaded right now, read through
// the system D-Bus (ARCHITECTURE.md §3, Services module). It is the cheap
// half of the Services listing: ListUnits answers in milliseconds and
// never scans the unit files on disk. UnitCache merges in the cached file
// state; callers that only need live state, like the dashboard attention
// panel, use this method directly.
func (s System) LoadedUnits() ([]core.Service, error) {
	if err := s.requireLive(); err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), systemBusTimeout)
	defer cancel()
	conn, err := dbus.NewSystemConnectionContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("collectors: connect to system bus: %w", err)
	}
	defer conn.Close()

	units, err := conn.ListUnitsContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("collectors: list units: %w", err)
	}
	return mapUnits(units), nil
}

// UnitFiles lists every unit file known to systemd with its enablement
// state. This is the expensive half of the Services listing, so callers
// should cache it; UnitCache does.
func (s System) UnitFiles() ([]dbus.UnitFile, error) {
	if err := s.requireLive(); err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), systemBusTimeout)
	defer cancel()
	conn, err := dbus.NewSystemConnectionContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("collectors: connect to system bus: %w", err)
	}
	defer conn.Close()

	files, err := conn.ListUnitFilesContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("collectors: list unit files: %w", err)
	}
	return files, nil
}

// UnitCache is the Services module's read port (ARCHITECTURE.md §3/§5):
// every Units call refreshes the live listing through ListUnits, while
// the expensive ListUnitFiles metadata is reused for defaultUnitFilesTTL.
// The cache serializes refreshes so concurrent rounds share one
// ListUnitFiles call, and a failed refresh keeps the last good file state
// for another TTL; a failure before the first successful refresh is
// returned. The zero value is not usable: build one with NewUnitCache.
type UnitCache struct {
	loadUnits func() ([]core.Service, error)
	loadFiles func() ([]dbus.UnitFile, error)
	ttl       time.Duration
	now       func() time.Time

	mu        sync.Mutex
	files     []dbus.UnitFile
	filesAt   time.Time
	haveFiles bool
}

// NewUnitCache returns the Services listing backed by sys. The first
// Units call pays one ListUnitFiles round; later rounds reuse it until
// the TTL expires.
func NewUnitCache(sys System) *UnitCache {
	return newUnitCache(sys.LoadedUnits, sys.UnitFiles, defaultUnitFilesTTL, time.Now)
}

// newUnitCache is the test seam: loadUnits/loadFiles replace the bus and
// now replaces the clock, so cache behavior is exercised without a live
// system.
func newUnitCache(loadUnits func() ([]core.Service, error),
	loadFiles func() ([]dbus.UnitFile, error),
	ttl time.Duration, now func() time.Time) *UnitCache {
	if ttl <= 0 {
		ttl = defaultUnitFilesTTL
	}
	if now == nil {
		now = time.Now
	}
	return &UnitCache{
		loadUnits: loadUnits,
		loadFiles: loadFiles,
		ttl:       ttl,
		now:       now,
	}
}

// Units returns the merged Services listing: live unit state from
// ListUnits plus the cached enablement metadata from ListUnitFiles. A
// failed ListUnitFiles round with last-good metadata is transparent; a
// failure before any successful metadata round returns the live units
// alongside the error so the caller can keep its last-good screen state.
func (c *UnitCache) Units() ([]core.Service, error) {
	units, err := c.loadUnits()
	if err != nil {
		return nil, err
	}
	files, err := c.cachedFiles()
	if err != nil {
		return units, fmt.Errorf("collectors: list unit files: %w", err)
	}
	return mergeLoaded(units, files), nil
}

// cachedFiles returns the unit-file metadata, refreshing it only when the
// TTL expired. Holding the lock during the refresh makes concurrent
// rounds share one call; on error the last good listing is reused for a
// full TTL so a flaky bus cannot trigger a retry every round.
func (c *UnitCache) cachedFiles() ([]dbus.UnitFile, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.now()
	if c.haveFiles && now.Sub(c.filesAt) < c.ttl {
		return c.files, nil
	}

	files, err := c.loadFiles()
	if err != nil {
		if c.haveFiles {
			c.filesAt = now
			return c.files, nil
		}
		return nil, err
	}
	c.files = files
	c.filesAt = now
	c.haveFiles = true
	return files, nil
}

// mergeUnits folds systemd's two listings into one .service listing:
// the loaded units with their live state, plus the on-disk unit files
// the manager has not loaded. It is pure — no bus, no filesystem — so
// tests exercise it with hand-built D-Bus values and no connection at
// all (ARCHITECTURE.md §10 parser purity).
//
// Loaded units keep their listing order and gain the enablement state
// of their unit file. On-disk-only units follow in file-listing order
// as Name + FileState plus the "unloaded"/inactive/dead triple
// (core.Service documents the label). The merge keeps only .service
// names — the Services screen lists services (ARCHITECTURE.md §3), so
// timer, socket and target files stay out of the listing.
func mergeUnits(units []dbus.UnitStatus, files []dbus.UnitFile) []core.Service {
	return mergeLoaded(mapUnits(units), files)
}

// mergeLoaded folds an already-mapped live listing with the unit-file
// metadata. It is the merge UnitCache runs after collecting ListUnits and
// the cached ListUnitFiles; mergeUnits is the same operation for raw
// D-Bus fixtures. The rest of the contract lives on mergeUnits above.
func mergeLoaded(units []core.Service, files []dbus.UnitFile) []core.Service {
	// Enablement state per unit name. go-systemd names the state field
	// Type: systemd's D-Bus ListUnitFiles returns (path, state) pairs
	// and the struct field names predate that reading. The same name
	// can be listed more than once — an /etc copy shadowing the distro
	// file in /usr/lib, or a wants-directory symlink — so the map
	// applies the dedup rule of moreInformativeState.
	states := make(map[string]string, len(files))
	for _, f := range files {
		name := filepath.Base(f.Path)
		if !strings.HasSuffix(name, ".service") {
			continue
		}
		if prev, ok := states[name]; ok {
			states[name] = moreInformativeState(prev, f.Type)
		} else {
			states[name] = f.Type
		}
	}

	// Loaded units first, in listing order, keeping their live state
	// triple and gaining the file's enablement state.
	out := make([]core.Service, 0, len(units)+len(states))
	seen := make(map[string]bool, len(units))
	for _, svc := range units {
		if !strings.HasSuffix(svc.Name, ".service") || seen[svc.Name] {
			continue
		}
		seen[svc.Name] = true
		svc.FileState = states[svc.Name]
		out = append(out, svc)
	}

	// On-disk-only units last, in file-listing order so the output is
	// deterministic; FileState reads the deduped map, not the raw
	// entry, so a "bad" first listing does not shadow a readable
	// duplicate.
	for _, f := range files {
		name := filepath.Base(f.Path)
		if !strings.HasSuffix(name, ".service") || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, core.Service{
			Name:      name,
			Load:      "unloaded",
			Active:    "inactive",
			Sub:       "dead",
			FileState: states[name],
		})
	}
	return out
}

// moreInformativeState resolves two enablement states reported for the
// same unit name. First occurrence wins, except that an empty state or
// systemd's "bad" — its label for a unit file it could not make sense
// of — loses to any later state that says something. Ties therefore
// stay stable on the first listing while the most informative state
// survives.
func moreInformativeState(kept, next string) string {
	if kept == "" || kept == "bad" {
		return next
	}
	return kept
}

// mapUnits converts raw D-Bus unit statuses into core.Service values. It
// is pure — no bus, no clock, no filesystem — so tests exercise it with
// hand-built dbus.UnitStatus values and no connection at all.
func mapUnits(units []dbus.UnitStatus) []core.Service {
	out := make([]core.Service, 0, len(units))
	for _, u := range units {
		out = append(out, core.Service{
			Name:        u.Name,
			Description: u.Description,
			Load:        u.LoadState,
			Active:      u.ActiveState,
			Sub:         u.SubState,
		})
	}
	return out
}

// Compile-time proof that UnitCache satisfies the Services read port.
var _ core.UnitLister = (*UnitCache)(nil)
