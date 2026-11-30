// Package service implements the lifecycle commands used by OPNsense configd:
// starting and stopping one daemon process per configured node.
package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/config"
)

// ErrNotImplemented marks behaviour scheduled for a later phase.
var ErrNotImplemented = errors.New("not implemented yet")

// ListNodes returns every node configuration present on disk.
func ListNodes(dir string) ([]*config.Node, error) {
	if dir == "" {
		dir = config.NodesDir
	}

	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var nodes []*config.Node
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		node, err := config.Load(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, node)
	}
	return nodes, nil
}

// Status is the reported state of a node.
type Status string

// Possible node states.
const (
	StatusRunning  Status = "running"
	StatusStopped  Status = "stopped"
	StatusDisabled Status = "disabled"
	StatusUnknown  Status = "unknown"
)

// PIDAlive reports whether a process with the given PID exists.
func PIDAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	// Signal 0 performs the kernel's existence and permission check without
	// delivering anything to the process.
	return process.Signal(syscall.Signal(0)) == nil
}

// ReadPID reads a PID file, returning 0 when absent or invalid.
func ReadPID(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	var pid int
	if _, err := fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &pid); err != nil {
		return 0
	}
	return pid
}

// NodeStatus reports the runtime state of a node.
func NodeStatus(node *config.Node) Status {
	pid := ReadPID(node.PIDFile)
	if pid == 0 {
		return StatusStopped
	}
	if PIDAlive(pid) {
		return StatusRunning
	}
	return StatusStopped
}
