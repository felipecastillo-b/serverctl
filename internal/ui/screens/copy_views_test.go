package screens

import (
	"testing"
	"time"

	"github.com/felipecastillo-b/serverctl/internal/core"
)

// TestCopyTextPayloadsMultiView pins the view-switching table payloads:
// one line, tab-separated cells in the table's column order, full model
// values with no display padding or ellipsis clipping.
func TestCopyTextPayloadsMultiView(t *testing.T) {
	fs := core.Partition{
		Device: "/dev/sda2", Mount: "/", FSType: "ext4",
		Total: 100 << 30, Used: 20 << 30, Avail: 80 << 30, UsedPct: 20,
	}
	if got, want := fsCopyText(fs),
		"/dev/sda2\t/\text4\t100.0 GiB\t20.0 GiB\t80.0 GiB\t20%"; got != want {
		t.Errorf("fsCopyText = %q, want %q", got, want)
	}

	disk := core.Disk{
		Name: "sda", Model: "WDC", SizeBytes: 240 << 30,
		Partitions: []core.Partition{{Device: "sda1"}, {Device: "sda2"}},
		Reads:      61736, Writes: 88433,
	}
	if got, want := diskCopyText(disk),
		"sda\tWDC\t240.0 GiB\t2\t61736\t88433"; got != want {
		t.Errorf("diskCopyText = %q, want %q", got, want)
	}

	iface := core.NetworkInterface{
		Name: "eth0", Up: true, Addrs: []string{"192.168.1.10", "fe80::1"},
		Rx: 123456789, Tx: 98765432, RxRate: 1024, TxRate: 2048,
	}
	if got, want := ifaceCopyText(iface),
		"eth0\tup\t192.168.1.10,fe80::1\t117.7 MiB\t94.2 MiB\t1.0 KiB/s\t2.0 KiB/s"; got != want {
		t.Errorf("ifaceCopyText = %q, want %q", got, want)
	}

	if got, want := portCopyText(core.ListenPort{
		Proto: "tcp6", Addr: "::", Port: 22, PID: 1, Process: "systemd",
	}), "tcp6\t[::]\t22\t1\tsystemd"; got != want {
		t.Errorf("portCopyText = %q, want %q", got, want)
	}
	if got, want := portCopyText(core.ListenPort{
		Proto: "tcp", Addr: "127.0.0.1", Port: 8080,
	}), "tcp\t127.0.0.1\t8080\t-\t-"; got != want {
		t.Errorf("unresolved portCopyText = %q, want %q", got, want)
	}

	if got, want := connCopyText(core.Connection{
		Proto: "tcp", LocalAddr: "192.168.1.10", LocalPort: 40010,
		RemoteAddr: "142.250.79.46", RemotePort: 443, State: "ESTABLISHED",
	}), "tcp\t192.168.1.10:40010\t142.250.79.46:443\tESTABLISHED"; got != want {
		t.Errorf("connCopyText = %q, want %q", got, want)
	}

	if got, want := sessionCopyText(core.UserSession{
		User: "alice", TTY: "pts/0", From: "192.168.1.50",
		LoginAt: time.Date(2026, 10, 9, 12, 50, 4, 0, time.UTC),
	}), "alice\tpts/0\t192.168.1.50\tOct 09 12:50:04"; got != want {
		t.Errorf("sessionCopyText = %q, want %q", got, want)
	}

	if got, want := attemptCopyText(core.SSHAttempt{
		Time: time.Date(2026, 10, 9, 13, 49, 30, 0, time.UTC),
		User: "root", SourceIP: "203.0.113.7", Success: false,
	}), "Oct 09 13:49:30\troot\t203.0.113.7\tfailed"; got != want {
		t.Errorf("attemptCopyText = %q, want %q", got, want)
	}
	if got, want := attemptCopyText(core.SSHAttempt{
		Time: time.Date(2026, 10, 9, 12, 50, 4, 0, time.UTC),
		User: "alice", SourceIP: "192.168.1.50", Success: true,
	}), "Oct 09 12:50:04\talice\t192.168.1.50\tok"; got != want {
		t.Errorf("accepted attemptCopyText = %q, want %q", got, want)
	}
}

func TestTableCopySelectedRowMultiView(t *testing.T) {
	t.Run("storage", func(t *testing.T) {
		s := newStorageScreen(t, &fakeStorageLister{
			filesystems: fsFixture, disks: diskFixture,
		})
		var got string
		s.setCopier(func(text string) { got = text })
		s.table.SetCursor(0)
		if _, cmd, handled := s.UpdateKey(keyMsg("y")); !handled || cmd == nil {
			t.Fatal("filesystems y must claim the copy")
		}
		if want := fsCopyText(s.fsView[0]); got != want {
			t.Errorf("filesystems copied = %q, want %q", got, want)
		}

		s.toggleView()
		s.table.SetCursor(0)
		if _, cmd, handled := s.UpdateKey(keyMsg("y")); !handled || cmd == nil {
			t.Fatal("disks y must claim the copy")
		}
		if want := diskCopyText(s.diskView[0]); got != want {
			t.Errorf("disks copied = %q, want %q", got, want)
		}
	})

	t.Run("network", func(t *testing.T) {
		s := newNetworkScreen(t,
			&fakeNetLister{ifaces: netFixture},
			&fakeSockLister{listeners: portsFixture, conns: connsFixture})
		var got string
		s.setCopier(func(text string) { got = text })
		s.table.SetCursor(0)
		if _, cmd, handled := s.UpdateKey(keyMsg("y")); !handled || cmd == nil {
			t.Fatal("interfaces y must claim the copy")
		}
		if want := ifaceCopyText(s.ifaceView[0]); got != want {
			t.Errorf("interfaces copied = %q, want %q", got, want)
		}

		s.cycleView()
		s.table.SetCursor(0)
		if _, cmd, handled := s.UpdateKey(keyMsg("y")); !handled || cmd == nil {
			t.Fatal("ports y must claim the copy")
		}
		if want := portCopyText(s.portView[0]); got != want {
			t.Errorf("ports copied = %q, want %q", got, want)
		}

		s.cycleView()
		s.table.SetCursor(0)
		if _, cmd, handled := s.UpdateKey(keyMsg("y")); !handled || cmd == nil {
			t.Fatal("connections y must claim the copy")
		}
		if want := connCopyText(s.connView[0]); got != want {
			t.Errorf("connections copied = %q, want %q", got, want)
		}
	})

	t.Run("users", func(t *testing.T) {
		s := newAccessScreen(t,
			&fakeSessionLister{sessions: sessionsFixture},
			&fakeAttemptLister{attempts: attemptsFixture})
		var got string
		s.setCopier(func(text string) { got = text })
		s.table.SetCursor(0)
		if _, cmd, handled := s.UpdateKey(keyMsg("y")); !handled || cmd == nil {
			t.Fatal("sessions y must claim the copy")
		}
		if want := sessionCopyText(s.sessionsList[0]); got != want {
			t.Errorf("sessions copied = %q, want %q", got, want)
		}

		s.cycleView()
		s.table.SetCursor(0)
		if _, cmd, handled := s.UpdateKey(keyMsg("y")); !handled || cmd == nil {
			t.Fatal("attempts y must claim the copy")
		}
		if want := attemptCopyText(s.attemptsList[0]); got != want {
			t.Errorf("attempts copied = %q, want %q", got, want)
		}
	})
}

// TestMultiViewCopyEmptySelectionIsNoop proves the view-switching table
// screens treat an empty listing as a no-op: no copier call and no
// feedback timer.
func TestMultiViewCopyEmptySelectionIsNoop(t *testing.T) {
	cases := []struct {
		name string
		copy func(copier Copier) bool
	}{
		{"storage", func(c Copier) bool {
			s := &storage{}
			s.setCopier(c)
			return s.copySelected() != nil
		}},
		{"network", func(c Copier) bool {
			s := &network{}
			s.setCopier(c)
			return s.copySelected() != nil
		}},
		{"users", func(c Copier) bool {
			s := &access{}
			s.setCopier(c)
			return s.copySelected() != nil
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			if tc.copy(func(string) { called = true }) {
				t.Error("an empty listing must not arm copy feedback")
			}
			if called {
				t.Error("an empty listing must not call the copier")
			}
		})
	}
}
