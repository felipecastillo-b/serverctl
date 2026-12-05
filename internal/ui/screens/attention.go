package screens

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/felipecastillo-b/serverctl/internal/core"
)

// The attention panel's policy of ROADMAP P3 and ARCHITECTURE.md §3/§5.
const (
	// defaultAttentionInterval is the panel's slow cadence, matching the
	// storage and SSH attempt chains. The config `intervals.attention`
	// override replaces it.
	defaultAttentionInterval = 30 * time.Second
	// attentionFullFSPct is the filesystem threshold: at or above it the
	// filesystem joins the panel. The comparison is the collector's raw
	// UsedPct, the same value the storage color policy reads.
	attentionFullFSPct = 85.0
	// attentionSSHWindow bounds "recent" SSH failures.
	attentionSSHWindow = 24 * time.Hour
	// attentionPreviewMax caps each category's preview at three items;
	// the rest collapse into +N so the strip stays compact.
	attentionPreviewMax = 3
	// attentionCollectionTimeout bounds one attention round. A blocked
	// source (a hung bus call, a stale network mount) must degrade to a
	// per-source error instead of leaving the panel on collecting...
	// forever.
	attentionCollectionTimeout = 10 * time.Second
)

// attentionSource identifies one independently collected category.
type attentionSource int

const (
	attentionUnitsSource attentionSource = iota
	attentionFilesystemsSource
	attentionSSHSource
)

// attentionSourceResult is one source's contribution to a round.
type attentionSourceResult struct {
	source      attentionSource
	units       []core.Service
	filesystems []core.Partition
	attempts    []core.SSHAttempt
	err         error
}

// The per-source keys of attentionDataMsg.errs and the last-good maps.
const (
	attentionSourceUnits       = "units"
	attentionSourceFilesystems = "filesystems"
	attentionSourceSSH         = "ssh"
)

// attentionTickMsg re-arms one round of the attention chain.
type attentionTickMsg struct{}

// attentionDataMsg carries one slow attention round: the three source
// listings plus their independent errors, so one failed source never
// hides the others (§5).
type attentionDataMsg struct {
	units          []core.Service
	filesystems    []core.Partition
	failedAttempts []core.SSHAttempt
	errs           map[string]error
}

// attentionState is the dashboard's attention panel state: the last good
// listings, per-source errors and last-good stamps, the selected
// actionable row, and the rendered row geometry for mouse hit-testing.
type attentionState struct {
	units          []core.Service
	filesystems    []core.Partition
	failedAttempts []core.SSHAttempt
	errs           map[string]error
	lastGood       map[string]time.Time
	loaded         bool
	cursor         int
	topY           int
	bottomY        int
	rowY           []int
}

// attentionItem is one rendered attention row: a category title, its
// bounded preview, the owning module for an actionable row, and the
// severity tone the panel renders it in.
type attentionItem struct {
	kind       AttentionKind
	title      string
	detail     string
	target     ID
	selectable bool
	severity   attentionSeverity
}

// attentionSeverity maps a category to the theme role the panel uses.
type attentionSeverity int

const (
	attentionInfo attentionSeverity = iota
	attentionWarning
	attentionDanger
)

// newAttentionState returns an empty panel with initialized maps.
func newAttentionState() attentionState {
	return attentionState{
		errs:     map[string]error{},
		lastGood: map[string]time.Time{},
	}
}

// withDefaults fills any unset navigation binding with the built-in
// dashboard selection keys, so a hand-built NavKeys can never leave the
// panel unreachable in tests.
func (n NavKeys) withDefaults() NavKeys {
	if len(n.Up.Keys()) == 0 {
		n.Up = key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "attention up"))
	}
	if len(n.Down.Keys()) == 0 {
		n.Down = key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "attention down"))
	}
	if len(n.Select.Keys()) == 0 {
		n.Select = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "jump to module"))
	}
	return n
}

// tickAttention schedules the next self-armed attention round. The chain
// dies naturally while the dashboard is inactive — the router delivers
// attentionTickMsg to the active screen only — and Init restarts it on
// re-entry, the §5 cancellable-on-switch story every module chain follows.
func (d *dashboard) tickAttention() tea.Cmd {
	interval := d.attentionInterval
	if interval <= 0 {
		interval = defaultAttentionInterval
	}
	return tea.Tick(interval, func(time.Time) tea.Msg {
		return attentionTickMsg{}
	})
}

// collectAttention gathers the three slow sources asynchronously, each
// with its own error so a failed source keeps its last good data (§5).
// Units are read through LoadedUnits (ListUnits only): failed units are
// always loaded, and the attention round must not pay the ListUnitFiles
// cost that the Services screen caches. Load and the core count are not
// collected here: the dashboard's 2 s snapshot already owns them and the
// load row reads that live state.
func (d *dashboard) collectAttention() tea.Cmd {
	return func() tea.Msg {
		return collectAttentionRoundAt(
			d.sys.LoadedUnits, d.sys.Filesystems, d.sys.Attempts,
			attentionCollectionTimeout, d.now,
		)
	}
}

// collectAttentionRound runs the three sources concurrently and bounds
// the whole round. A source that does not answer before the timeout is
// reported as a timeout error while the completed categories still ride
// back, so one hung call can never leave the panel collecting forever.
// The source goroutines send into a buffered channel, so a late answer
// after the round returned drains and exits instead of blocking.
func collectAttentionRound(
	unitsFn func() ([]core.Service, error),
	filesystemsFn func() ([]core.Partition, error),
	attemptsFn func() ([]core.SSHAttempt, error),
	timeout time.Duration,
) attentionDataMsg {
	return collectAttentionRoundAt(unitsFn, filesystemsFn, attemptsFn, timeout, time.Now)
}

// collectAttentionRoundAt is collectAttentionRound with an injected clock for
// the SSH recency window. The dashboard passes its own clock so demo mode's
// fixed timestamps stay actionable; tests keep the wall-clock wrapper above.
func collectAttentionRoundAt(
	unitsFn func() ([]core.Service, error),
	filesystemsFn func() ([]core.Partition, error),
	attemptsFn func() ([]core.SSHAttempt, error),
	timeout time.Duration,
	now func() time.Time,
) attentionDataMsg {
	if timeout <= 0 {
		timeout = attentionCollectionTimeout
	}
	if now == nil {
		now = time.Now
	}

	msg := attentionDataMsg{errs: map[string]error{}}
	results := make(chan attentionSourceResult, 3)
	go func() {
		units, err := unitsFn()
		results <- attentionSourceResult{source: attentionUnitsSource, units: units, err: err}
	}()
	go func() {
		filesystems, err := filesystemsFn()
		results <- attentionSourceResult{source: attentionFilesystemsSource, filesystems: filesystems, err: err}
	}()
	go func() {
		attempts, err := attemptsFn()
		results <- attentionSourceResult{source: attentionSSHSource, attempts: attempts, err: err}
	}()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	completed := map[attentionSource]bool{}
	for len(completed) < 3 {
		select {
		case result := <-results:
			if completed[result.source] {
				continue
			}
			completed[result.source] = true
			if result.err != nil {
				msg.errs[attentionSourceKey(result.source)] = result.err
				continue
			}
			switch result.source {
			case attentionUnitsSource:
				msg.units = result.units
			case attentionFilesystemsSource:
				msg.filesystems = result.filesystems
			case attentionSSHSource:
				msg.failedAttempts = recentFailedAttempts(result.attempts, now())
			}
		case <-timer.C:
			for _, source := range []attentionSource{
				attentionUnitsSource, attentionFilesystemsSource, attentionSSHSource,
			} {
				if !completed[source] {
					msg.errs[attentionSourceKey(source)] = fmt.Errorf(
						"timed out after %s", timeout)
				}
			}
			return msg
		}
	}
	return msg
}

// attentionSourceKey maps a source to its attentionDataMsg.errs key.
func attentionSourceKey(source attentionSource) string {
	switch source {
	case attentionUnitsSource:
		return attentionSourceUnits
	case attentionFilesystemsSource:
		return attentionSourceFilesystems
	case attentionSSHSource:
		return attentionSourceSSH
	default:
		return ""
	}
}

// applyAttention stores one round: a good source replaces its listing
// and stamp, a failed source keeps the last good listing and records its
// error. The panel marks itself loaded on any round, so an all-failed
// first round still explains itself instead of claiming to be collecting.
func (d *dashboard) applyAttention(msg attentionDataMsg) {
	if msg.errs == nil {
		msg.errs = map[string]error{}
	}
	if d.attention.errs == nil {
		d.attention.errs = map[string]error{}
	}
	if d.attention.lastGood == nil {
		d.attention.lastGood = map[string]time.Time{}
	}
	d.attention.errs = msg.errs
	good := time.Now()
	if _, failed := msg.errs[attentionSourceUnits]; !failed {
		d.attention.units = msg.units
		d.attention.lastGood[attentionSourceUnits] = good
	}
	if _, failed := msg.errs[attentionSourceFilesystems]; !failed {
		d.attention.filesystems = msg.filesystems
		d.attention.lastGood[attentionSourceFilesystems] = good
	}
	if _, failed := msg.errs[attentionSourceSSH]; !failed {
		d.attention.failedAttempts = msg.failedAttempts
		d.attention.lastGood[attentionSourceSSH] = good
	}
	d.attention.loaded = true
	d.clampAttentionCursor()
}

// attentionItems derives the visible rows from the last good listings and
// the live snapshot: failed services, full filesystems, a load row above
// capacity (informational: the dashboard already owns it), and recent
// failed SSH attempts. Categories with nothing to report are omitted.
func (d *dashboard) attentionItems() []attentionItem {
	items := make([]attentionItem, 0, 4)

	if failed := failedUnits(d.attention.units); len(failed) > 0 {
		names := make([]string, len(failed))
		for i, unit := range failed {
			names[i] = unit.Name
		}
		items = append(items, attentionItem{
			kind:       AttentionFailedUnits,
			title:      fmt.Sprintf("Failed units (%d)", len(failed)),
			detail:     previewList(names, attentionPreviewMax),
			target:     Services,
			selectable: true,
			severity:   attentionDanger,
		})
	}

	if full := fullFilesystems(d.attention.filesystems); len(full) > 0 {
		labels := make([]string, len(full))
		severity := attentionWarning
		for i, part := range full {
			labels[i] = fmt.Sprintf("%s %.0f%%", filesystemLabel(part), math.Ceil(part.UsedPct))
			if part.UsedPct >= 90 {
				severity = attentionDanger
			}
		}
		items = append(items, attentionItem{
			kind:       AttentionFilesystems,
			title:      fmt.Sprintf("Filesystems ≥85%% (%d)", len(full)),
			detail:     previewList(labels, attentionPreviewMax),
			target:     Storage,
			selectable: true,
			severity:   severity,
		})
	}

	if cores := d.snap.CPU.Cores; cores > 0 && d.snap.Load.Load1 > float64(cores) {
		pct := d.snap.Load.Load1 / float64(cores) * 100
		items = append(items, attentionItem{
			title:    "Load",
			detail:   fmt.Sprintf("1m %.2f > %s (%.0f%%)", d.snap.Load.Load1, coreCountText(cores), pct),
			severity: attentionDanger,
		})
	}

	if n := len(d.attention.failedAttempts); n > 0 {
		labels := make([]string, n)
		for i, attempt := range d.attention.failedAttempts {
			labels[i] = attemptLabel(attempt)
		}
		items = append(items, attentionItem{
			kind:       AttentionSSHAttempts,
			title:      fmt.Sprintf("Failed SSH (%d, 24h)", n),
			detail:     previewList(labels, attentionPreviewMax),
			target:     Users,
			selectable: true,
			severity:   attentionWarning,
		})
	}

	return items
}

// clampAttentionCursor keeps the selection inside the actionable rows
// after a round shrinks the categories.
func (d *dashboard) clampAttentionCursor() {
	n := len(selectableAttentionItems(d.attentionItems()))
	if n == 0 {
		d.attention.cursor = 0
		return
	}
	if d.attention.cursor < 0 {
		d.attention.cursor = 0
	}
	if d.attention.cursor >= n {
		d.attention.cursor = n - 1
	}
}

// selectableAttentionItems returns the rows the keyboard and mouse can
// select, in render order; the informational load row is not one.
func selectableAttentionItems(items []attentionItem) []attentionItem {
	out := make([]attentionItem, 0, len(items))
	for _, item := range items {
		if item.selectable {
			out = append(out, item)
		}
	}
	return out
}

// failedUnits returns the failed .service units, sorted by name. The
// .service filter matches the Services screen's own listing, so the
// panel's jump lands on a row that screen actually shows.
func failedUnits(units []core.Service) []core.Service {
	out := make([]core.Service, 0, len(units))
	for _, unit := range units {
		if !strings.HasSuffix(unit.Name, ".service") || !strings.EqualFold(unit.Active, "failed") {
			continue
		}
		out = append(out, unit)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// fullFilesystems returns the filesystems at or above the panel's
// threshold, fullest first with the mount path as the tie-break.
func fullFilesystems(parts []core.Partition) []core.Partition {
	out := make([]core.Partition, 0, len(parts))
	for _, part := range parts {
		if part.UsedPct < attentionFullFSPct {
			continue
		}
		out = append(out, part)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].UsedPct != out[j].UsedPct {
			return out[i].UsedPct > out[j].UsedPct
		}
		return out[i].Mount < out[j].Mount
	})
	return out
}

// recentFailedAttempts drops successful attempts and failures older than
// the panel's window, newest first. The port promises newest-first order,
// but sorting here keeps the preview honest if a future adapter drifts.
func recentFailedAttempts(attempts []core.SSHAttempt, now time.Time) []core.SSHAttempt {
	cutoff := now.Add(-attentionSSHWindow)
	out := make([]core.SSHAttempt, 0, len(attempts))
	for _, attempt := range attempts {
		if attempt.Success || attempt.Time.Before(cutoff) {
			continue
		}
		out = append(out, attempt)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Time.After(out[j].Time)
	})
	return out
}

// previewList joins up to max items and collapses the remainder into a
// +N suffix.
func previewList(items []string, max int) string {
	if max <= 0 || len(items) == 0 {
		return ""
	}
	if len(items) <= max {
		return strings.Join(items, ", ")
	}
	return strings.Join(items[:max], ", ") + fmt.Sprintf(", +%d", len(items)-max)
}

// filesystemLabel is the mount point, the device as a fallback, or a
// placeholder for a usage-only fixture row.
func filesystemLabel(part core.Partition) string {
	if part.Mount != "" {
		return part.Mount
	}
	if part.Device != "" {
		return part.Device
	}
	return "?"
}

// attemptLabel names an attempt by account and source, degrading to
// whichever half exists.
func attemptLabel(attempt core.SSHAttempt) string {
	switch {
	case attempt.User != "" && attempt.SourceIP != "":
		return attempt.User + "@" + attempt.SourceIP
	case attempt.User != "":
		return attempt.User
	case attempt.SourceIP != "":
		return attempt.SourceIP
	default:
		return "?"
	}
}
