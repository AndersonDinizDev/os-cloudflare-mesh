package service

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/config"
)

type fakeSystem struct {
	commands [][]string
	alive    map[int]bool
	signals  []int
	nowValue time.Time
}

func newFakeSystem() *fakeSystem {
	return &fakeSystem{alive: map[int]bool{}, nowValue: time.Unix(0, 0)}
}

func (f *fakeSystem) runner(t *testing.T, dir string) *Runner {
	t.Helper()

	r := &Runner{
		Binary:     "/usr/local/sbin/cfmesh",
		DaemonPath: "/usr/sbin/daemon",
		LogDir:     filepath.Join(dir, "log"),
	}

	r.run = func(name string, args ...string) error {
		f.commands = append(f.commands, append([]string{name}, args...))
		// Simulate daemon(8) starting a process that writes the PID file.
		for i, arg := range args {
			if arg == "--config" && i+1 < len(args) {
				path := args[i+1]
				node, err := config.Load(path)
				if err != nil {
					return err
				}
				if err := os.WriteFile(node.PIDFile, []byte("4242\n"), 0o644); err != nil {
					return err
				}
				f.alive[4242] = true
			}
		}
		return nil
	}
	r.alive = func(pid int) bool { return f.alive[pid] }
	r.signal = func(pid int, sig syscall.Signal) error {
		f.signals = append(f.signals, pid)
		if sig == syscall.SIGTERM {
			f.alive[pid] = false
		}
		return nil
	}
	r.now = func() time.Time { return f.nowValue }
	r.sleep = func(d time.Duration) { f.nowValue = f.nowValue.Add(d) }

	return r
}

func newTestNode(t *testing.T, dir string) *config.Node {
	t.Helper()

	node := &config.Node{
		UUID:       "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		DeviceName: "test",
		PIDFile:    filepath.Join(dir, "cfmesh.pid"),
		Registration: config.Registration{
			ID:         "t.01",
			EndpointV4: "162.159.197.2",
		},
	}
	if err := node.Save(dir); err != nil {
		t.Fatal(err)
	}

	loaded, err := config.Load(filepath.Join(dir, node.UUID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}

func TestRunnerStartBuildsDaemonCommand(t *testing.T) {
	dir := t.TempDir()
	fake := newFakeSystem()
	r := fake.runner(t, dir)
	node := newTestNode(t, dir)

	if err := r.Start(node); err != nil {
		t.Fatalf("Runner.Start(%q) error = %v, want nil", node.UUID, err)
	}

	if len(fake.commands) != 1 {
		t.Fatalf("commands = %d, want 1", len(fake.commands))
	}
	got := fake.commands[0]
	want := []string{"/usr/sbin/daemon", "-o", filepath.Join(dir, "log", "cfmesh-"+node.UUID+".log"),
		"/usr/local/sbin/cfmesh", "daemon", "--config", node.ConfigPath()}
	if len(got) != len(want) {
		t.Fatalf("daemon command = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("command[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestRunnerStartIdempotent(t *testing.T) {
	dir := t.TempDir()
	fake := newFakeSystem()
	r := fake.runner(t, dir)
	node := newTestNode(t, dir)

	if err := r.Start(node); err != nil {
		t.Fatal(err)
	}
	if err := r.Start(node); err != nil {
		t.Fatal(err)
	}

	if len(fake.commands) != 1 {
		t.Errorf("daemon was spawned %d times, want 1", len(fake.commands))
	}
}

func TestRunnerStartFailsWhenProcessNeverAppears(t *testing.T) {
	dir := t.TempDir()
	fake := newFakeSystem()
	r := fake.runner(t, dir)
	node := newTestNode(t, dir)

	r.run = func(string, ...string) error { return nil }

	if err := r.Start(node); err == nil {
		t.Fatal("Start() reported success without a running process")
	}
}

func TestRunnerStop(t *testing.T) {
	dir := t.TempDir()
	fake := newFakeSystem()
	r := fake.runner(t, dir)
	node := newTestNode(t, dir)

	if err := r.Start(node); err != nil {
		t.Fatal(err)
	}
	if err := r.Stop(node); err != nil {
		t.Fatalf("Runner.Stop(%q) error = %v, want nil", node.UUID, err)
	}

	if len(fake.signals) != 1 || fake.signals[0] != 4242 {
		t.Errorf("signals = %v, want one SIGTERM to 4242", fake.signals)
	}
	if _, err := os.Stat(node.PIDFile); !errors.Is(err, os.ErrNotExist) {
		t.Error("Stop() left the PID file behind, want it removed")
	}
}

func TestRunnerStopWhenNotRunning(t *testing.T) {
	dir := t.TempDir()
	fake := newFakeSystem()
	r := fake.runner(t, dir)
	node := newTestNode(t, dir)

	if err := r.Stop(node); err != nil {
		t.Fatalf("Runner.Stop(%q) on a stopped node = %v, want nil", node.UUID, err)
	}
	if len(fake.signals) != 0 {
		t.Errorf("signals = %v, want none", fake.signals)
	}
}

func TestRunnerRestart(t *testing.T) {
	dir := t.TempDir()
	fake := newFakeSystem()
	r := fake.runner(t, dir)
	node := newTestNode(t, dir)

	if err := r.Start(node); err != nil {
		t.Fatal(err)
	}
	fake.alive[4242] = false

	if err := r.Restart(node); err != nil {
		t.Fatalf("Runner.Restart(%q) error = %v, want nil", node.UUID, err)
	}
	if len(fake.commands) != 2 {
		t.Errorf("commands = %d, want 2", len(fake.commands))
	}
}

func TestRunnerStartAll(t *testing.T) {
	dir := t.TempDir()
	fake := newFakeSystem()
	r := fake.runner(t, dir)
	newTestNode(t, dir)

	summary, err := r.StartAll(dir)
	if err != nil {
		t.Fatalf("Runner.StartAll(%q) error = %v, want nil", dir, err)
	}
	if summary != "started 1/1" {
		t.Errorf("Runner.StartAll(%q) summary = %q, want %q", dir, summary, "started 1/1")
	}
}

func TestRunnerStartAllEmpty(t *testing.T) {
	dir := t.TempDir()
	fake := newFakeSystem()
	r := fake.runner(t, dir)

	summary, err := r.StartAll(dir)
	if err != nil {
		t.Fatalf("Runner.StartAll(%q) error = %v, want nil", dir, err)
	}
	if summary != "no nodes configured" {
		t.Errorf("Runner.StartAll(empty dir) summary = %q, want %q", summary, "no nodes configured")
	}
}
