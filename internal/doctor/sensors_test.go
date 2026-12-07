package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/felipecastillo-b/serverctl/internal/core"
)

func TestSensorsCheck(t *testing.T) {
	tests := []struct {
		name   string
		read   func() ([]core.SensorReading, error)
		hwmon  func() (bool, error)
		want   Status
		detail string
	}{
		{
			name: "temperature sensors",
			read: func() ([]core.SensorReading, error) {
				return []core.SensorReading{{Name: "coretemp", Label: "Package id 0", Celsius: 40}}, nil
			},
			want:   Pass,
			detail: "temperature sensor",
		},
		{
			name:   "no hwmon is normal",
			read:   func() ([]core.SensorReading, error) { return nil, nil },
			hwmon:  func() (bool, error) { return false, nil },
			want:   Pass,
			detail: "normal on VPS",
		},
		{
			name:   "hwmon without temperatures",
			read:   func() ([]core.SensorReading, error) { return nil, nil },
			hwmon:  func() (bool, error) { return true, nil },
			want:   Warn,
			detail: "no temperature inputs",
		},
		{
			name:   "read failure",
			read:   func() ([]core.SensorReading, error) { return nil, errors.New("read hwmon: denied") },
			want:   Warn,
			detail: "cannot read",
		},
		{
			name:   "hwmon stat failure",
			read:   func() ([]core.SensorReading, error) { return nil, nil },
			hwmon:  func() (bool, error) { return false, errors.New("stat denied") },
			want:   Warn,
			detail: "cannot inspect",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := sensorsCheck(tt.read, tt.hwmon).Run(context.Background())

			if res.Status != tt.want {
				t.Errorf("status = %v, want %v (detail %q)", res.Status, tt.want, res.Detail)
			}
			if !strings.Contains(res.Detail, tt.detail) {
				t.Errorf("detail = %q, want it to contain %q", res.Detail, tt.detail)
			}
			if res.Status == Warn && res.Fix == "" {
				t.Error("warning has no fix advice")
			}
		})
	}
}
