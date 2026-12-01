package screens

import (
	"strings"
	"testing"
	"time"

	"github.com/felipecastillo-b/serverctl/internal/core"
)

// TestLogsEntryDetailPreservesMultiLineMessages pins the P2 journal fix: the
// entry detail keeps every physical line of a stacked message, strips CRLF
// carriage returns and aligns continuations under the Message value column.
// The list row keeps its own single-line flattening.
func TestLogsEntryDetailPreservesMultiLineMessages(t *testing.T) {
	tests := []struct {
		name    string
		message string
		want    []string // continuation lines after the Message field
	}{
		{"stacked lines", "alpha\nbeta\ngamma", []string{"beta", "gamma"}},
		{"blank line", "alpha\n\nbeta", []string{"", "beta"}},
		{"crlf", "alpha\r\nbeta", []string{"beta"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newLogsScreen(t, &fakeJournal{tail: []core.JournalEntry{{
				Time: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), Unit: "sshd.service",
				Priority: 6, Message: tt.message,
			}}, tailCursor: "c1"})

			cmd := s.entryDetail(s.view[s.selected])
			if cmd == nil {
				t.Fatal("entryDetail must emit a command")
			}
			msg, ok := cmd().(OpenDetailMsg)
			if !ok {
				t.Fatalf("entryDetail produced %T, want OpenDetailMsg", cmd())
			}

			index := -1
			for i, line := range msg.Lines {
				if strings.HasPrefix(line, "Message:") {
					index = i
					break
				}
			}
			if index < 0 {
				t.Fatalf("detail has no Message field: %v", msg.Lines)
			}
			if !strings.HasSuffix(msg.Lines[index], "alpha") {
				t.Errorf("Message field = %q, want the first line alpha", msg.Lines[index])
			}

			indent := strings.Repeat(" ", len("Priority:")+2)
			got := msg.Lines[index+1:]
			if len(got) != len(tt.want) {
				t.Fatalf("detail has %d continuation lines, want %d:\n%v", len(got), len(tt.want), msg.Lines)
			}
			for i, want := range tt.want {
				if got[i] != indent+want {
					t.Errorf("continuation %d = %q, want %q", i, got[i], indent+want)
				}
			}
		})
	}
}

// TestLogsListRowStaysSingleLine protects the list's row contract while the
// detail preserves the message: embedded newlines and tabs must not shift the
// rows the selection and click hit-test index.
func TestLogsListRowStaysSingleLine(t *testing.T) {
	s := newLogsScreen(t, &fakeJournal{tail: []core.JournalEntry{{
		Time: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), Unit: "sshd.service",
		Priority: 6, Message: "alpha\nbeta\tgamma",
	}}, tailCursor: "c1"})

	view := s.View(80, 10)
	if !strings.Contains(view, "alpha beta gamma") {
		t.Errorf("the list row must flatten the message to one line:\n%s", view)
	}
	if strings.Contains(view, "alpha\nbeta") {
		t.Errorf("the list row leaked a raw newline:\n%q", view)
	}
}
