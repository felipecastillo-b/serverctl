package demo

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/felipecastillo-b/serverctl/internal/collectors"
	"github.com/felipecastillo-b/serverctl/internal/core"
)

const (
	giB = uint64(1) << 30
	miB = uint64(1) << 20
)

// Hostname is the fixed demo host shown in the header and dashboard.
const Hostname = "serverctl-demo"

var (
	demoKernel = core.KernelInfo{
		Release:       "6.12.7-demo",
		Version:       "#1 SMP PREEMPT_DYNAMIC Demo",
		Arch:          "x86_64",
		HardwareModel: "Demo Edge Server",
	}
	demoMemory = core.MemoryInfo{
		Total:     32 * giB,
		Used:      14 * giB,
		Available: 18 * giB,
		SwapTotal: 8 * giB,
		SwapUsed:  512 * miB,
	}
	demoLoad    = core.LoadAvg{Load1: 1.42, Load5: 1.18, Load15: 0.96}
	demoUptime  = 18*24*time.Hour + 7*time.Hour + 41*time.Minute
	demoCPU     = "AMD EPYC 7B13 8-Core Processor"
	demoSensors = []core.SensorReading{
		{Name: "coretemp", Label: "Package id 0", Celsius: 46},
		{Name: "coretemp", Label: "Core 0", Celsius: 42},
		{Name: "coretemp", Label: "Core 1", Celsius: 44},
		{Name: "coretemp", Label: "Core 2", Celsius: 43},
		{Name: "coretemp", Label: "Core 3", Celsius: 45},
		{Name: "coretemp", Label: "Core 4", Celsius: 41},
		{Name: "coretemp", Label: "Core 5", Celsius: 43},
		{Name: "coretemp", Label: "Core 6", Celsius: 42},
		{Name: "coretemp", Label: "Core 7", Celsius: 44},
		{Name: "nvme", Label: "Composite", Celsius: 38.9},
		{Name: "acpitz", Label: "temp1", Celsius: 27.8},
	}
	// coreBusy is the per-core busy percentage of the demo CPU sequence.
	// The aggregate is their average; the sequence advances one tick per
	// dashboard round, so the first round baselines and later rounds are
	// measured.
	coreBusy = []uint64{28, 34, 41, 22, 55, 37, 18, 46}
)

// cpuSamples builds the cumulative /proc/stat-shaped sample for tick. Every
// core contributes 100 jiffies per tick, split between busy and idle, so the
// tracker's delta math reports exactly coreBusy.
func cpuSamples(tick int) (collectors.CPUSample, []collectors.CPUSample) {
	ticks := uint64(tick)
	per := make([]collectors.CPUSample, len(coreBusy))
	var aggregate collectors.CPUSample
	for i, busy := range coreBusy {
		per[i] = collectors.CPUSample{
			User: ticks * busy,
			Idle: ticks * (100 - busy),
		}
		aggregate.User += per[i].User
		aggregate.Idle += per[i].Idle
	}
	return aggregate, per
}

func (d *dashboardSource) Hostname() (string, error) { return Hostname, nil }

func (d *dashboardSource) Kernel() (core.KernelInfo, error) { return demoKernel, nil }

func (d *dashboardSource) CPUStats() (collectors.CPUSample, []collectors.CPUSample, error) {
	d.tick++
	aggregate, per := cpuSamples(d.tick)
	return aggregate, per, nil
}

func (d *dashboardSource) CPUModel() (string, error) { return demoCPU, nil }

func (d *dashboardSource) Memory() (core.MemoryInfo, error) { return demoMemory, nil }

func (d *dashboardSource) LoadAvg() (core.LoadAvg, error) { return demoLoad, nil }

func (d *dashboardSource) Uptime() (time.Duration, error) { return demoUptime, nil }

func (d *dashboardSource) Sensors() ([]core.SensorReading, error) {
	return append([]core.SensorReading(nil), demoSensors...), nil
}

func (p *processSource) Processes() ([]core.Process, error) {
	p.tick++
	ticks := uint64(p.tick)
	out := make([]core.Process, len(demoProcesses))
	for i, fixture := range demoProcesses {
		out[i] = fixture.proc
		out[i].Jiffies = ticks * fixture.jiffiesPerTick
	}
	return out, nil
}

func (p *processSource) CPUStats() (collectors.CPUSample, []collectors.CPUSample, error) {
	p.total += 1000
	return collectors.CPUSample{
		User: p.total * 35 / 100,
		Idle: p.total * 65 / 100,
	}, nil, nil
}

func (b *base) Units() ([]core.Service, error) {
	return b.unitListing(), nil
}

func (b *base) LoadedUnits() ([]core.Service, error) {
	return b.unitListing(), nil
}

// unitListing returns a fresh copy of the service fixtures with the
// simulated lifecycle states overlaid: the Services screen and the
// dashboard attention panel then agree on what a demo action did.
func (b *base) unitListing() []core.Service {
	out := append([]core.Service(nil), demoUnits...)
	if b.units != nil {
		b.units.apply(out)
	}
	return out
}

func (b *base) Filesystems() ([]core.Partition, error) {
	return append([]core.Partition(nil), demoFilesystems...), nil
}

func (b *base) Disks() ([]core.Disk, error) {
	out := make([]core.Disk, len(demoDisks))
	for i, disk := range demoDisks {
		out[i] = disk
		out[i].Partitions = append([]core.Partition(nil), disk.Partitions...)
	}
	return out, nil
}

func (b *base) Interfaces() ([]core.NetworkInterface, error) {
	b.netTick++
	tick := uint64(b.netTick)
	out := make([]core.NetworkInterface, len(demoInterfaces))
	for i, fixture := range demoInterfaces {
		out[i] = fixture.iface
		out[i].Addrs = append([]string(nil), fixture.iface.Addrs...)
		out[i].Rx += tick * fixture.rxPerTick
		out[i].Tx += tick * fixture.txPerTick
	}
	return out, nil
}

func (b *base) Listeners() ([]core.ListenPort, error) {
	return append([]core.ListenPort(nil), demoListeners...), nil
}

func (b *base) Connections() ([]core.Connection, error) {
	return append([]core.Connection(nil), demoConnections...), nil
}

func (b *base) Count() (core.PackageCount, error) {
	return core.PackageCount{Distro: "arch", Manager: "pacman", Installed: 1287}, nil
}

func (b *base) Sessions() ([]core.UserSession, error) {
	return append([]core.UserSession(nil), demoSessions...), nil
}

func (b *base) Attempts() ([]core.SSHAttempt, error) {
	return append([]core.SSHAttempt(nil), demoAttempts...), nil
}

func (b *base) Containers() (core.ContainerList, error) {
	return core.ContainerList{
		Runtime:    demoContainers.Runtime,
		Containers: append([]core.Container(nil), demoContainers.Containers...),
	}, nil
}

const journalCursorPrefix = "demo-journal-"

func journalCursor(index int) string {
	return fmt.Sprintf("%s%d", journalCursorPrefix, index)
}

func parseJournalCursor(cursor string) (int, bool) {
	if !strings.HasPrefix(cursor, journalCursorPrefix) {
		return 0, false
	}
	index, err := strconv.Atoi(strings.TrimPrefix(cursor, journalCursorPrefix))
	if err != nil || index < 0 || index >= len(demoJournal) {
		return 0, false
	}
	return index, true
}

// Tail returns the last limit entries for unit (empty means all units),
// oldest first, plus the cursor of the newest returned entry.
func (b *base) Tail(unit string, limit int) ([]core.JournalEntry, string, error) {
	var entries []core.JournalEntry
	var indexes []int
	for i, entry := range demoJournal {
		if unit == "" || entry.Unit == unit {
			entries = append(entries, entry)
			indexes = append(indexes, i)
		}
	}
	if len(entries) == 0 {
		return nil, "", nil
	}
	start := 0
	if limit > 0 && len(entries) > limit {
		start = len(entries) - limit
	}
	return append([]core.JournalEntry(nil), entries[start:]...),
		journalCursor(indexes[len(indexes)-1]), nil
}

// After returns the entries strictly after cursor for unit, oldest first,
// plus the new head cursor. A malformed or out-of-range cursor reports
// core.ErrStaleCursor, mirroring a rotated journal.
func (b *base) After(unit, cursor string, limit int) ([]core.JournalEntry, string, error) {
	index, ok := parseJournalCursor(cursor)
	if !ok {
		return nil, "", core.ErrStaleCursor
	}
	var out []core.JournalEntry
	last := index
	for i := index + 1; i < len(demoJournal); i++ {
		if unit != "" && demoJournal[i].Unit != unit {
			continue
		}
		out = append(out, demoJournal[i])
		last = i
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	if len(out) == 0 {
		return nil, cursor, nil
	}
	return out, journalCursor(last), nil
}

var demoUnits = []core.Service{
	{Name: "backup.service", Description: "Nightly backup to offsite storage", Load: "loaded", Active: "failed", Sub: "failed", FileState: "enabled"},
	{Name: "fail2ban.service", Description: "Ban hosts that cause multiple authentication errors", Load: "loaded", Active: "failed", Sub: "failed", FileState: "enabled"},
	{Name: "nginx.service", Description: "A high performance web server and reverse proxy", Load: "loaded", Active: "active", Sub: "running", FileState: "enabled"},
	{Name: "postgresql.service", Description: "PostgreSQL database server", Load: "loaded", Active: "active", Sub: "running", FileState: "enabled"},
	{Name: "redis.service", Description: "Redis in-memory data store", Load: "loaded", Active: "active", Sub: "running", FileState: "enabled"},
	{Name: "sshd.service", Description: "OpenSSH Daemon", Load: "loaded", Active: "active", Sub: "running", FileState: "enabled"},
	{Name: "docker.service", Description: "Docker Application Container Engine", Load: "loaded", Active: "active", Sub: "running", FileState: "enabled"},
	{Name: "containerd.service", Description: "containerd container runtime", Load: "loaded", Active: "active", Sub: "running", FileState: "enabled"},
	{Name: "prometheus.service", Description: "Prometheus monitoring system", Load: "loaded", Active: "inactive", Sub: "dead", FileState: "disabled"},
	{Name: "systemd-timesyncd.service", Description: "Network Time Synchronization", Load: "loaded", Active: "active", Sub: "running", FileState: "enabled"},
	{Name: "cronie.service", Description: "Periodic command scheduler", Load: "loaded", Active: "active", Sub: "running", FileState: "enabled"},
	{Name: "logrotate.service", Description: "Rotate log files", Load: "loaded", Active: "inactive", Sub: "dead", FileState: "static"},
}

var demoJournal = []core.JournalEntry{
	{Time: Now.Add(-20 * time.Minute), Unit: "cronie.service", Priority: 6, Message: "(root) CMD (run-parts /etc/cron.hourly)"},
	{Time: Now.Add(-18 * time.Minute), Unit: "sshd.service", Priority: 4, Message: "Failed password for invalid user admin from 198.51.100.23 port 40222 ssh2"},
	{Time: Now.Add(-17 * time.Minute), Unit: "fail2ban.service", Priority: 5, Message: "Ban 198.51.100.23"},
	{Time: Now.Add(-15 * time.Minute), Unit: "sshd.service", Priority: 6, Message: "Accepted publickey for demo from 192.0.2.44 port 51234 ssh2"},
	{Time: Now.Add(-12 * time.Minute), Unit: "systemd", Priority: 6, Message: "Started Nightly backup to offsite storage."},
	{Time: Now.Add(-10 * time.Minute), Unit: "backup.service", Priority: 4, Message: "Backup job finished with warnings: 2 files skipped"},
	{Time: Now.Add(-8 * time.Minute), Unit: "nginx.service", Priority: 3, Message: "worker process 1105 exited on signal 9"},
	{Time: Now.Add(-6 * time.Minute), Unit: "kernel", Priority: 4, Message: "TCP: request_sock_TCP: Possible SYN flooding on port 80. Sending cookies."},
	{Time: Now.Add(-4 * time.Minute), Unit: "postgresql.service", Priority: 6, Message: "database system is ready to accept connections"},
	{Time: Now.Add(-2 * time.Minute), Unit: "prometheus.service", Priority: 6, Message: "Completed loading of configuration file"},
	{Time: Now.Add(-1 * time.Minute), Unit: "sshd.service", Priority: 4, Message: "Failed password for root from 198.51.100.23 port 40224 ssh2"},
	{Time: Now.Add(-30 * time.Second), Unit: "fail2ban.service", Priority: 5, Message: "Ban 198.51.100.23"},
}

func usagePercent(used, avail uint64) float64 {
	if used+avail == 0 {
		return 0
	}
	return float64(used) / float64(used+avail) * 100
}

func filesystem(device, mount, fstype string, total, used, avail uint64) core.Partition {
	return core.Partition{
		Device: device, Mount: mount, FSType: fstype,
		Total: total, Used: used, Avail: avail,
		UsedPct: usagePercent(used, avail),
	}
}

var demoFilesystems = []core.Partition{
	filesystem("/dev/mapper/vg-root", "/", "ext4", 80*giB, 32*giB, 48*giB),
	filesystem("/dev/mapper/vg-var", "/var", "xfs", 100*giB, 91*giB, 9*giB),
	filesystem("/dev/mapper/vg-home", "/home", "ext4", 200*giB, 120*giB, 80*giB),
	filesystem("/dev/nvme0n1p1", "/boot", "vfat", giB, 300*miB, 724*miB),
	filesystem("tmpfs", "/run", "tmpfs", 3*giB, 100*miB, 3*giB-100*miB),
}

var demoDisks = []core.Disk{
	{
		Name: "nvme0n1", Model: "Samsung SSD 990 PRO 2TB",
		SizeBytes: 2 * (1 << 40), Reads: 1_284_552, Writes: 803_114,
		Partitions: []core.Partition{
			{Device: "nvme0n1p1", Total: giB},
			{Device: "nvme0n1p2", Total: 2*(1<<40) - giB},
		},
	},
	{
		Name: "sda", Model: "WDC WD40EFZX-68AWUN0",
		SizeBytes: 4 * (1 << 40), Reads: 214_008, Writes: 156_772,
		Partitions: []core.Partition{{Device: "sda1", Total: 4 * (1 << 40)}},
	},
}

type ifaceFixture struct {
	iface     core.NetworkInterface
	rxPerTick uint64
	txPerTick uint64
}

var demoInterfaces = []ifaceFixture{
	{
		iface: core.NetworkInterface{
			Name: "lo", Up: true, Addrs: []string{"127.0.0.1", "::1"},
			Rx: 5_123_456_789, Tx: 5_123_456_789,
		},
		rxPerTick: 12_000, txPerTick: 12_000,
	},
	{
		iface: core.NetworkInterface{
			Name: "eth0", MAC: "52:54:00:12:34:56", Up: true,
			Addrs: []string{"192.0.2.10", "2001:db8::10"},
			Rx:    123_456_789, Tx: 98_765_432,
		},
		rxPerTick: 1_500_000, txPerTick: 900_000,
	},
	{
		iface: core.NetworkInterface{
			Name: "wg0", Up: true, Addrs: []string{"10.8.0.1"},
			Rx: 45_678_901, Tx: 23_456_789,
		},
		rxPerTick: 80_000, txPerTick: 60_000,
	},
	{
		iface: core.NetworkInterface{
			Name: "docker0", MAC: "02:42:ac:11:00:01", Up: true,
			Addrs: []string{"172.17.0.1"},
			Rx:    34_567_890, Tx: 45_678_901,
		},
		rxPerTick: 200_000, txPerTick: 150_000,
	},
}

var demoListeners = []core.ListenPort{
	{Proto: "tcp", Addr: "0.0.0.0", Port: 22, PID: 812, Process: "sshd"},
	{Proto: "tcp6", Addr: "::", Port: 22, PID: 812, Process: "sshd"},
	{Proto: "tcp", Addr: "0.0.0.0", Port: 80, PID: 1104, Process: "nginx"},
	{Proto: "tcp", Addr: "0.0.0.0", Port: 443, PID: 1104, Process: "nginx"},
	{Proto: "tcp", Addr: "127.0.0.1", Port: 5432, PID: 1180, Process: "postgres"},
	{Proto: "tcp", Addr: "127.0.0.1", Port: 6379, PID: 1210, Process: "redis-server"},
	{Proto: "tcp", Addr: "127.0.0.1", Port: 9090, PID: 1602, Process: "prometheus"},
	{Proto: "udp", Addr: "127.0.0.1", Port: 53, PID: 511, Process: "systemd-resolve"},
}

var demoConnections = []core.Connection{
	{Proto: "tcp", LocalAddr: "192.0.2.10", LocalPort: 22, RemoteAddr: "198.51.100.77", RemotePort: 51000, State: "ESTABLISHED"},
	{Proto: "tcp", LocalAddr: "192.0.2.10", LocalPort: 443, RemoteAddr: "203.0.113.50", RemotePort: 51234, State: "ESTABLISHED"},
	{Proto: "tcp", LocalAddr: "127.0.0.1", LocalPort: 5432, RemoteAddr: "127.0.0.1", RemotePort: 41000, State: "ESTABLISHED"},
	{Proto: "tcp", LocalAddr: "127.0.0.1", LocalPort: 6379, RemoteAddr: "127.0.0.1", RemotePort: 41002, State: "ESTABLISHED"},
	{Proto: "tcp", LocalAddr: "192.0.2.10", LocalPort: 80, RemoteAddr: "198.51.100.23", RemotePort: 40222, State: "TIME_WAIT"},
}

var demoSessions = []core.UserSession{
	{User: "demo", TTY: "tty1", From: "", LoginAt: Now.Add(-2 * time.Hour)},
	{User: "root", TTY: "pts/0", From: "192.0.2.44", LoginAt: Now.Add(-45 * time.Minute)},
	{User: "deploy", TTY: "pts/1", From: "198.51.100.77", LoginAt: Now.Add(-15 * time.Minute)},
	{User: "demo", TTY: "pts/2", From: "192.0.2.44", LoginAt: Now.Add(-5 * time.Minute)},
}

var demoAttempts = []core.SSHAttempt{
	{Time: Now.Add(-1 * time.Minute), User: "root", SourceIP: "198.51.100.23", Success: false},
	{Time: Now.Add(-3 * time.Minute), User: "admin", SourceIP: "198.51.100.23", Success: false},
	{Time: Now.Add(-9 * time.Minute), User: "demo", SourceIP: "203.0.113.9", Success: false},
	{Time: Now.Add(-15 * time.Minute), User: "demo", SourceIP: "192.0.2.44", Success: true},
	{Time: Now.Add(-45 * time.Minute), User: "root", SourceIP: "192.0.2.44", Success: true},
	{Time: Now.Add(-2 * time.Hour), User: "oracle", SourceIP: "198.51.100.23", Success: false},
}

var demoContainers = core.ContainerList{
	Runtime: "docker",
	Containers: []core.Container{
		{ID: "3f2c1a9b8d7e6f5a4b3c2d1e0f9a8b7c6d5e4f3a2b1c0d9e8f7a6b5c4d3e2f1a", Name: "web", Image: "nginx:1.27-alpine", State: "running", Created: Now.Add(-3 * 24 * time.Hour)},
		{ID: "8a7b6c5d4e3f2a1b0c9d8e7f6a5b4c3d2e1f0a9b8c7d6e5f4a3b2c1d0e9f8a7b", Name: "db", Image: "postgres:16-alpine", State: "running", Created: Now.Add(-10 * 24 * time.Hour)},
		{ID: "c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2", Name: "cache", Image: "redis:7-alpine", State: "running", Created: Now.Add(-3 * 24 * time.Hour)},
		{ID: "5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b1c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f", Name: "worker", Image: "ghcr.io/example/worker:2.4.1", State: "running", Created: Now.Add(-24 * time.Hour)},
		{ID: "9b8c7d6e5f4a3b2c1d0e9f8a7b6c5d4e3f2a1b0c9d8e7f6a5b4c3d2e1f0a9b8c", Name: "migrate", Image: "ghcr.io/example/migrate:2.4.1", State: "exited", Created: Now.Add(-48 * time.Hour)},
	},
}

type processFixture struct {
	proc           core.Process
	jiffiesPerTick uint64
}

var demoProcesses = []processFixture{
	{proc: core.Process{PID: 1, PPID: 0, Name: "systemd", State: 'S', User: "root", Cmdline: "/sbin/init", RSS: 12 * miB, StartTime: Now.Add(-demoUptime)}, jiffiesPerTick: 20},
	{proc: core.Process{PID: 2, PPID: 0, Name: "kthreadd", State: 'S', User: "root", Cmdline: "[kthreadd]", RSS: 0, StartTime: Now.Add(-demoUptime)}, jiffiesPerTick: 0},
	{proc: core.Process{PID: 412, PPID: 1, Name: "systemd-journald", State: 'S', User: "root", Cmdline: "/usr/lib/systemd/systemd-journald", RSS: 38 * miB, StartTime: Now.Add(-demoUptime)}, jiffiesPerTick: 8},
	{proc: core.Process{PID: 511, PPID: 1, Name: "systemd-resolve", State: 'S', User: "systemd-resolve", Cmdline: "/usr/lib/systemd/systemd-resolved", RSS: 9 * miB, StartTime: Now.Add(-demoUptime)}, jiffiesPerTick: 2},
	{proc: core.Process{PID: 512, PPID: 1, Name: "systemd-udevd", State: 'S', User: "root", Cmdline: "/usr/lib/systemd/systemd-udevd", RSS: 9 * miB, StartTime: Now.Add(-demoUptime)}, jiffiesPerTick: 5},
	{proc: core.Process{PID: 812, PPID: 1, Name: "sshd", State: 'S', User: "root", Cmdline: "sshd: /usr/bin/sshd -D [listener]", RSS: 14 * miB, StartTime: Now.Add(-demoUptime)}, jiffiesPerTick: 10},
	{proc: core.Process{PID: 901, PPID: 1, Name: "crond", State: 'S', User: "root", Cmdline: "/usr/bin/crond -n", RSS: 4 * miB, StartTime: Now.Add(-demoUptime)}, jiffiesPerTick: 4},
	{proc: core.Process{PID: 1104, PPID: 1, Name: "nginx", State: 'S', User: "root", Cmdline: "nginx: master process /usr/bin/nginx -g daemon off;", RSS: 18 * miB, StartTime: Now.Add(-72 * time.Hour)}, jiffiesPerTick: 2},
	{proc: core.Process{PID: 1105, PPID: 1104, Name: "nginx", State: 'S', User: "http", Cmdline: "nginx: worker process", RSS: 42 * miB, StartTime: Now.Add(-72 * time.Hour)}, jiffiesPerTick: 80},
	{proc: core.Process{PID: 1180, PPID: 1, Name: "postgres", State: 'S', User: "postgres", Cmdline: "/usr/bin/postgres -D /var/lib/postgres/data", RSS: 1200 * miB, StartTime: Now.Add(-240 * time.Hour)}, jiffiesPerTick: 120},
	{proc: core.Process{PID: 1210, PPID: 1, Name: "redis-server", State: 'S', User: "redis", Cmdline: "/usr/bin/redis-server 127.0.0.1:6379", RSS: 96 * miB, StartTime: Now.Add(-240 * time.Hour)}, jiffiesPerTick: 95},
	{proc: core.Process{PID: 1440, PPID: 1, Name: "dockerd", State: 'S', User: "root", Cmdline: "/usr/bin/dockerd -H fd://", RSS: 210 * miB, StartTime: Now.Add(-168 * time.Hour)}, jiffiesPerTick: 40},
	{proc: core.Process{PID: 1455, PPID: 1, Name: "containerd", State: 'S', User: "root", Cmdline: "/usr/bin/containerd", RSS: 140 * miB, StartTime: Now.Add(-168 * time.Hour)}, jiffiesPerTick: 30},
	{proc: core.Process{PID: 1602, PPID: 1, Name: "prometheus", State: 'S', User: "prometheus", Cmdline: "/usr/bin/prometheus --config.file=/etc/prometheus/prometheus.yml", RSS: 512 * miB, StartTime: Now.Add(-120 * time.Hour)}, jiffiesPerTick: 60},
	{proc: core.Process{PID: 1701, PPID: 1, Name: "node", State: 'S', User: "demo", Cmdline: "/usr/bin/node /srv/app/server.js", RSS: 640 * miB, StartTime: Now.Add(-3 * time.Hour)}, jiffiesPerTick: 175},
	{proc: core.Process{PID: 1810, PPID: 1, Name: "python3", State: 'R', User: "demo", Cmdline: "/usr/bin/python3 /srv/app/worker.py", RSS: 380 * miB, StartTime: Now.Add(-3 * time.Hour)}, jiffiesPerTick: 25},
	{proc: core.Process{PID: 2001, PPID: 1, Name: "fail2ban-server", State: 'S', User: "root", Cmdline: "/usr/bin/python3 /usr/bin/fail2ban-server -b", RSS: 64 * miB, StartTime: Now.Add(-240 * time.Hour)}, jiffiesPerTick: 3},
	{proc: core.Process{PID: 2100, PPID: 812, Name: "bash", State: 'S', User: "demo", Cmdline: "-bash", RSS: 6 * miB, StartTime: Now.Add(-15 * time.Minute)}, jiffiesPerTick: 1},
}
