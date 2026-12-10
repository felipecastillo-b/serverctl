package actions

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	// manageUnitsAction is the polkit action systemd checks for every unit
	// lifecycle mutation serverctl performs.
	manageUnitsAction = "org.freedesktop.systemd1.manage-units"
	// polkitTimeout bounds the read-only preflight so a wedged bus can
	// never delay a keypress for long. The query is local and normally
	// answers in well under a millisecond; a timeout degrades to the
	// existing post-failure hint.
	polkitTimeout = 750 * time.Millisecond
)

// PreflightWarning explains why a unit lifecycle action will probably need
// interactive authorization, and names the equivalent shell command. It is
// advisory: the caller may still attempt the action and let the current
// post-failure hint take over.
type PreflightWarning struct {
	Reason  string
	Command string
}

// UnitPreflighter is the optional read-only preflight port. A
// core.UnitManager that also implements it lets the UI warn before
// dispatching a mutation. The demo manager deliberately does not implement
// it.
type UnitPreflighter interface {
	Preflight(verb, unit string) *PreflightWarning
}

// polkitChecker is the injectable authorization query. It reports whether
// the current process is authorized without interaction and whether it
// could be authorized with interaction. The zero value of Actor uses the
// real D-Bus implementation.
type polkitChecker func(ctx context.Context, actionID string) (authorized, challenge bool, err error)

// Preflight reports whether a unit lifecycle verb would fail because polkit
// requires an authentication agent serverctl does not provide. Root is
// always authorized by polkit and skips the query; invalid names and unknown
// verbs never reach the bus or the command string.
func (a Actor) Preflight(verb, unit string) *PreflightWarning {
	euid := os.Geteuid
	if a.euid != nil {
		euid = a.euid
	}
	if euid() == 0 {
		return nil
	}

	switch verb {
	case "start", "stop", "restart":
	default:
		return nil
	}
	if err := validateUnitName(unit); err != nil {
		return nil
	}

	check := a.check
	if check == nil {
		check = checkPolkitAuthorization
	}
	ctx, cancel := context.WithTimeout(context.Background(), polkitTimeout)
	defer cancel()

	authorized, challenge, err := check(ctx, manageUnitsAction)
	if err != nil {
		if !sshSession() {
			return nil
		}
		return &PreflightWarning{
			Reason:  "could not check polkit; SSH needs interactive authentication",
			Command: "sudo systemctl " + verb + " " + unit,
		}
	}
	if authorized {
		return nil
	}

	reason := "polkit requires interactive authentication; serverctl cannot prompt"
	if !challenge {
		reason = "polkit denies unit management for this user"
	}
	return &PreflightWarning{
		Reason:  reason,
		Command: "sudo systemctl " + verb + " " + unit,
	}
}

// sshSession reports whether the process runs over SSH. It is only a
// fallback when the authoritative polkit query fails; the query itself
// covers local sessions without an agent too.
func sshSession() bool {
	return os.Getenv("SSH_CONNECTION") != "" ||
		os.Getenv("SSH_TTY") != "" ||
		os.Getenv("SSH_CLIENT") != ""
}

// polkitSubject is the (sa{sv}) subject argument of CheckAuthorization.
// serverctl asks about its own bus name, so the answer describes this exact
// process and session.
type polkitSubject struct {
	Kind    string
	Details map[string]interface{}
}

// polkitResult is the (bba{ss}) CheckAuthorization result.
type polkitResult struct {
	Authorized bool              `dbus:"IsAuthorized"`
	Challenge  bool              `dbus:"IsChallenge"`
	Details    map[string]string `dbus:"Details"`
}

// checkPolkitAuthorization performs the read-only query against polkitd.
// Flags are zero, so the call never blocks on an authentication agent.
func checkPolkitAuthorization(ctx context.Context, actionID string) (bool, bool, error) {
	conn, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		return false, false, fmt.Errorf("actions: connect to system bus: %w", err)
	}
	defer func() { _ = conn.Close() }()

	name := uniqueBusName(conn.Names())
	if name == "" {
		return false, false, errors.New("actions: system bus connection has no unique name")
	}

	subject := polkitSubject{
		Kind:    "system-bus-name",
		Details: map[string]interface{}{"name": name},
	}
	obj := conn.Object("org.freedesktop.PolicyKit1", dbus.ObjectPath("/org/freedesktop/PolicyKit1/Authority"))
	// The details map is empty on purpose: polkit only lets trusted callers
	// (uid 0 or the action owner) pass unit/verb details, so a unit-scoped
	// rule is invisible to this generic check. The warning is advisory for
	// exactly that reason; the mutation's own check still decides.
	call := obj.CallWithContext(ctx,
		"org.freedesktop.PolicyKit1.Authority.CheckAuthorization", 0,
		subject, actionID, map[string]string{}, uint32(0), "")
	if call.Err != nil {
		return false, false, fmt.Errorf("actions: polkit check: %w", call.Err)
	}

	var result polkitResult
	if err := call.Store(&result); err != nil {
		return false, false, fmt.Errorf("actions: decode polkit result: %w", err)
	}
	return result.Authorized, result.Challenge, nil
}

// uniqueBusName returns the connection's unique name (":1.x"), which is what
// a system-bus-name subject expects. The well-known names are irrelevant.
func uniqueBusName(names []string) string {
	for _, name := range names {
		if strings.HasPrefix(name, ":") {
			return name
		}
	}
	return ""
}

// Compile-time proof that the live actor implements the optional preflight
// port the UI type-asserts on.
var _ UnitPreflighter = Actor{}
