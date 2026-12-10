package screens

import (
	"github.com/felipecastillo-b/serverctl/internal/actions"
	"github.com/felipecastillo-b/serverctl/internal/core"
	"github.com/felipecastillo-b/serverctl/internal/ui/confirm"
)

// UnitPreflight adapts the optional actions.UnitPreflighter port to the
// screen's UnitAction vocabulary. It returns nil for managers without a
// preflight implementation, such as the demo manager and the test fakes.
func UnitPreflight(units core.UnitManager) func(UnitAction, string) *actions.PreflightWarning {
	preflighter, ok := units.(actions.UnitPreflighter)
	if !ok {
		return nil
	}
	return func(action UnitAction, unit string) *actions.PreflightWarning {
		return preflighter.Preflight(string(action), unit)
	}
}

// ApplyPreflightWarning configures a confirmation modal for the advisory
// polkit preflight: the reason, the exact equivalent command, the
// try-anyway/cancel labels and the c copy action. It is shared by the
// Services screen and the shell's palette confirmations.
func ApplyPreflightWarning(m *confirm.Model, warning *actions.PreflightWarning, copier Copier) {
	if warning == nil {
		return
	}
	m.SetDetail([]string{warning.Reason, "Equivalent command:", warning.Command})
	m.SetLabels("try anyway", "cancel")
	if copier != nil {
		m.SetCopy(warning.Command, copier)
	}
}
