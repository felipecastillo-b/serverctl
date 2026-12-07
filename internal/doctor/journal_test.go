package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestJournalCheck(t *testing.T) {
	tests := []struct {
		name    string
		entries int
		err     error
		want    Status
		detail  string
	}{
		{name: "readable", entries: 1, want: Pass, detail: "readable"},
		{name: "empty or unreadable", entries: 0, want: Warn, detail: "no entries"},
		{name: "permission denied", err: errors.New("permission denied"), want: Warn, detail: "permission denied"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := journalCheck(func() (int, error) {
				return tt.entries, tt.err
			}).Run(context.Background())

			if res.Status != tt.want {
				t.Errorf("status = %v, want %v (detail %q)", res.Status, tt.want, res.Detail)
			}
			if !strings.Contains(res.Detail, tt.detail) {
				t.Errorf("detail = %q, want it to contain %q", res.Detail, tt.detail)
			}
			if res.Status == Warn && !strings.Contains(res.Fix, "systemd-journal") {
				t.Errorf("fix = %q, want the journal group hint", res.Fix)
			}
		})
	}
}
