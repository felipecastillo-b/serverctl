package doctor

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/felipecastillo-b/serverctl/internal/core"
)

// sensorsCheck reports whether hwmon exposes temperature inputs. Sensors are
// optional: a headless VPS normally has no hwmon tree at all, which is a PASS,
// while an existing tree with no temp inputs is a WARN because the Dashboard
// panel will stay empty on hardware that could expose readings.
func sensorsCheck(read func() ([]core.SensorReading, error), hwmon func() (bool, error)) Check {
	return Check{Name: "sensors", Run: func(context.Context) Result {
		readings, err := read()
		if err != nil {
			return Result{
				Status: Warn,
				Detail: fmt.Sprintf("cannot read /sys/class/hwmon: %v", err),
				Fix:    "check that /sys is mounted and readable",
			}
		}
		if len(readings) > 0 {
			return Result{Status: Pass, Detail: fmt.Sprintf("%d temperature sensor(s) detected", len(readings))}
		}

		present, err := hwmon()
		if err != nil {
			return Result{
				Status: Warn,
				Detail: fmt.Sprintf("cannot inspect /sys/class/hwmon: %v", err),
				Fix:    "check that /sys is mounted and readable",
			}
		}
		if !present {
			return Result{Status: Pass, Detail: "no hwmon devices; sensors are optional (normal on VPS and many VMs)"}
		}
		return Result{
			Status: Warn,
			Detail: "hwmon devices exist but expose no temperature inputs",
			Fix:    "this is hardware-dependent; load the board's hwmon driver (for example coretemp on Intel) or ignore the empty sensors panel",
		}
	}}
}

// hwmonPresent distinguishes "no hwmon tree" from "hwmon exists but has no
// temperature inputs"; Sensors collapses both into an empty slice.
func hwmonPresent() (bool, error) {
	_, err := os.Stat("/sys/class/hwmon")
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}
