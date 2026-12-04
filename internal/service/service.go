// Package service implements the lifecycle helpers used by OPNsense configd.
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

// ListNodes loads every node configuration in dir. A missing directory yields no nodes and no error.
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

// Status is the lifecycle state reported for a node.
type Status string

// Node lifecycle states.
const (
	StatusRunning Status = "running"
	StatusStopped Status = "stopped"
)

// PIDAlive reports whether pid names a live process.
func PIDAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return process.Signal(syscall.Signal(0)) == nil
}

// ReadPID returns the PID stored in path, or 0 when the file is missing or unreadable.
func ReadPID(path string) int {
	data, err := os.ReadFile(path) // #nosec G304 -- the daemon builds this path under /var/run
	if err != nil {
		return 0
	}
	var pid int
	if _, err := fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &pid); err != nil {
		return 0
	}
	return pid
}

// NodeStatus reports whether the node daemon is running.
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
