package service

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/config"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/state"
)

// newTestNode writes a node configuration to dir and returns it reloaded, so
// callers exercise the same code path as the daemon.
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
		t.Fatalf("config.Node.Save(%q) error = %v, want nil", dir, err)
	}

	loaded, err := config.Load(filepath.Join(dir, node.UUID+".json"))
	if err != nil {
		t.Fatalf("config.Load(%q) error = %v, want nil", node.UUID+".json", err)
	}
	return loaded
}

func TestListNodes(t *testing.T) {
	dir := t.TempDir()
	newTestNode(t, dir)

	nodes, err := ListNodes(dir)
	if err != nil {
		t.Fatalf("ListNodes(%q) error = %v, want nil", dir, err)
	}
	if len(nodes) != 1 {
		t.Fatalf("ListNodes() returned %d nodes, want 1", len(nodes))
	}
	if nodes[0].UUID != "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee" {
		t.Errorf("nodes[0].UUID = %q, want %q", nodes[0].UUID, "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee")
	}
}

func TestListNodesMissingDir(t *testing.T) {
	nodes, err := ListNodes(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Fatalf("ListNodes(missing dir) error = %v, want nil", err)
	}
	if len(nodes) != 0 {
		t.Fatalf("ListNodes(missing dir) = %d nodes, want 0", len(nodes))
	}
}

func TestReadPID(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.pid")

	if got := ReadPID(path); got != 0 {
		t.Errorf("ReadPID(missing) = %d, want 0", got)
	}

	if err := os.WriteFile(path, []byte("4321\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ReadPID(path); got != 4321 {
		t.Errorf("ReadPID() = %d, want 4321", got)
	}

	if err := os.WriteFile(path, []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ReadPID(path); got != 0 {
		t.Errorf("ReadPID(garbage) = %d, want 0", got)
	}
}

func TestNodeStatusStopped(t *testing.T) {
	node := &config.Node{PIDFile: filepath.Join(t.TempDir(), "none.pid")}
	if got := NodeStatus(node); got != StatusStopped {
		t.Errorf("NodeStatus() = %q, want %q", got, StatusStopped)
	}
}

func TestNodeStatusRunningUsesOwnPID(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "self.pid")
	if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		t.Fatal(err)
	}

	node := &config.Node{PIDFile: path}
	if got := NodeStatus(node); got != StatusRunning {
		t.Errorf("NodeStatus() = %q, want %q", got, StatusRunning)
	}
}
func reportNode(t *testing.T, dir string) *config.Node {
	t.Helper()

	node := &config.Node{
		UUID:       "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		DeviceName: "lab",
		MTU:        1300,
		PIDFile:    filepath.Join(dir, "node.pid"),
		Registration: config.Registration{
			ID:         "t.01",
			ClientIPv4: "100.96.0.11",
			ClientIPv6: "2606:4700:cf1:1000::b",
			EndpointV4: "162.159.197.2",
		},
	}
	if err := node.Save(dir); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	return node
}

func writeOwnPID(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReportsConnected(t *testing.T) {
	dir := t.TempDir()
	stateDir := t.TempDir()
	now := time.Now().UTC()

	node := reportNode(t, dir)
	writeOwnPID(t, node.PIDFile)

	if err := state.Write(state.Path(stateDir, node.UUID), state.Report{
		UUID:      node.UUID,
		PID:       os.Getpid(),
		Interface: "cfm0",
		Connected: true,
		BytesIn:   1024,
		BytesOut:  2048,
		UpdatedAt: now.Add(-2 * time.Second),
	}); err != nil {
		t.Fatalf("state.Write() error = %v", err)
	}

	reports, err := Reports(dir, stateDir, now)
	if err != nil {
		t.Fatalf("Reports() error = %v", err)
	}
	if len(reports) != 1 {
		t.Fatalf("Reports() returned %d reports, want 1", len(reports))
	}

	got := reports[0]
	if got.Status != StatusRunning {
		t.Errorf("Status = %q, want %q", got.Status, StatusRunning)
	}
	if !got.Connected || got.Stale {
		t.Errorf("Connected/Stale = %v/%v, want true/false", got.Connected, got.Stale)
	}
	if got.Interface != "cfm0" || got.BytesIn != 1024 || got.BytesOut != 2048 {
		t.Errorf("report = %+v", got)
	}
	if got.StateAgeSeconds != 2 {
		t.Errorf("StateAgeSeconds = %d, want 2", got.StateAgeSeconds)
	}
	if got.MeshIPv4 != "100.96.0.11" || got.Endpoint != "162.159.197.2" {
		t.Errorf("node fields not copied: %+v", got)
	}
}

func TestReportsStaleState(t *testing.T) {
	dir := t.TempDir()
	stateDir := t.TempDir()
	now := time.Now().UTC()

	node := reportNode(t, dir)
	writeOwnPID(t, node.PIDFile)

	if err := state.Write(state.Path(stateDir, node.UUID), state.Report{
		UUID:      node.UUID,
		PID:       os.Getpid(),
		Connected: true,
		UpdatedAt: now.Add(-2 * StateMaxAge),
	}); err != nil {
		t.Fatal(err)
	}

	reports, err := Reports(dir, stateDir, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) != 1 {
		t.Fatalf("Reports() returned %d reports, want 1", len(reports))
	}
	if !reports[0].Stale {
		t.Error("Stale = false, want true")
	}
	if reports[0].Connected {
		t.Error("Connected = true for stale state, want false")
	}
}

func TestReportsStoppedNode(t *testing.T) {
	dir := t.TempDir()
	stateDir := t.TempDir()

	node := reportNode(t, dir)

	if err := state.Write(state.Path(stateDir, node.UUID), state.Report{
		UUID:      node.UUID,
		PID:       os.Getpid(),
		Connected: true,
		UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	reports, err := Reports(dir, stateDir, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) != 1 {
		t.Fatalf("Reports() returned %d reports, want 1", len(reports))
	}
	if reports[0].Status != StatusStopped {
		t.Errorf("Status = %q, want %q", reports[0].Status, StatusStopped)
	}
	if reports[0].Connected {
		t.Error("Connected = true without a running PID")
	}
}

func TestReportsWithoutState(t *testing.T) {
	dir := t.TempDir()
	reportNode(t, dir)

	reports, err := Reports(dir, t.TempDir(), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) != 1 {
		t.Fatalf("Reports() returned %d reports, want 1", len(reports))
	}
	if reports[0].Connected || reports[0].Stale {
		t.Errorf("Connected/Stale = %v/%v, want false/false", reports[0].Connected, reports[0].Stale)
	}
}
