package app

import (
	"reflect"
	"testing"

	"github.com/felipecastillo-b/serverctl/internal/config"
	"github.com/felipecastillo-b/serverctl/internal/demo"
)

// TestA7DemoCopierIsNoop proves --demo keeps NoopCopy even when a local
// clipboard fallback is configured, so the demo never executes a tool.
func TestA7DemoCopierIsNoop(t *testing.T) {
	cfg := config.Default()
	cfg.ClipboardFallback = config.ClipboardFallbackAuto
	m := NewDemo(cfg)
	if m.copier == nil ||
		reflect.ValueOf(m.copier).Pointer() != reflect.ValueOf(demo.NoopCopy).Pointer() {
		t.Error("demo did not install NoopCopy")
	}
}
