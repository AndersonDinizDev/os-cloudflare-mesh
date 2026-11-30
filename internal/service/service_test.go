package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/config"
)

func writeNode(t *testing.T, dir string) *config.Node {
	t.Helper()
	node := &config.Node{
		UUID:       "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		DeviceName: "test",
		Registration: config.Registration{
			ID:         "t.01",
			EndpointV4: "162.159.197.2",
		},
	}
	if err := node.Save(dir); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	return node
}

func TestListNodes(t *testing.T) {
	dir := t.TempDir()
	writeNode(t, dir)

	nodes, err := ListNodes(dir)
	if err != nil {
		t.Fatalf("ListNodes() error = %v", err)
	}
	if len(nodes) != 1 {
		t.Fatalf("ListNodes() returned %d nodes, want 1", len(nodes))
	}
	if nodes[0].UUID != "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee" {
		t.Errorf("unexpected UUID %q", nodes[0].UUID)
	}
}

func TestListNodesMissingDir(t *testing.T) {
	nodes, err := ListNodes(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Fatalf("ListNodes() error = %v", err)
	}
	if len(nodes) != 0 {
		t.Fatalf("expected no nodes, got %d", len(nodes))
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
	if err := os.WriteFile(path, []byte(itoa(os.Getpid())), 0o644); err != nil {
		t.Fatal(err)
	}

	node := &config.Node{PIDFile: path}
	if got := NodeStatus(node); got != StatusRunning {
		t.Errorf("NodeStatus() = %q, want %q", got, StatusRunning)
	}
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
