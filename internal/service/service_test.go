package service

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/config"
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
