package service

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/config"
)

const (
	defaultDaemonPath = "/usr/sbin/daemon"
	defaultLogDir     = "/var/log/cloudflaremesh"
	startTimeout      = 5 * time.Second
	stopTimeout       = 10 * time.Second
	pollInterval      = 100 * time.Millisecond
)

// Runner starts and stops one cfmesh daemon per node.
type Runner struct {
	Binary     string
	DaemonPath string
	LogDir     string

	run    func(name string, args ...string) error
	alive  func(pid int) bool
	signal func(pid int, sig syscall.Signal) error
	now    func() time.Time
	sleep  func(time.Duration)
}

// NewRunner returns a runner wired to the real system.
func NewRunner(binary string) *Runner {
	return &Runner{
		Binary:     binary,
		DaemonPath: defaultDaemonPath,
		LogDir:     defaultLogDir,
		run: func(name string, args ...string) error {
			return exec.Command(name, args...).Run()
		},
		alive: PIDAlive,
		signal: func(pid int, sig syscall.Signal) error {
			process, err := os.FindProcess(pid)
			if err != nil {
				return err
			}
			return process.Signal(sig)
		},
		now:   time.Now,
		sleep: time.Sleep,
	}
}

// Start launches the daemon for one node. It is idempotent: an already running
// node is left untouched.
func (r *Runner) Start(node *config.Node) error {
	if r.isRunning(node) {
		return nil
	}

	if r.Binary == "" {
		return errors.New("service: binary path is required")
	}
	if err := os.MkdirAll(r.LogDir, 0o755); err != nil {
		return err
	}

	logFile := filepath.Join(r.LogDir, "cfmesh-"+node.UUID+".log")
	args := []string{"-o", logFile, r.Binary, "daemon", "--config", node.ConfigPath()}

	if err := r.run(r.DaemonPath, args...); err != nil {
		return fmt.Errorf("service: start %s: %w", node.UUID, err)
	}

	deadline := r.now().Add(startTimeout)
	for r.now().Before(deadline) {
		if r.isRunning(node) {
			return nil
		}
		r.sleep(pollInterval)
	}
	return fmt.Errorf("service: %s did not start, see %s", node.UUID, logFile)
}

// isRunning reports whether the node has a live PID file.
func (r *Runner) isRunning(node *config.Node) bool {
	pid := ReadPID(node.PIDFile)
	return pid > 0 && r.alive(pid)
}

// Stop terminates the daemon for one node and cleans up its PID file.
func (r *Runner) Stop(node *config.Node) error {
	pid := ReadPID(node.PIDFile)
	if pid == 0 {
		return nil
	}

	if err := r.signal(pid, syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("service: stop %s: %w", node.UUID, err)
	}

	deadline := r.now().Add(stopTimeout)
	for r.now().Before(deadline) {
		if !r.alive(pid) {
			_ = os.Remove(node.PIDFile)
			return nil
		}
		r.sleep(pollInterval)
	}

	if err := r.signal(pid, syscall.SIGKILL); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("service: kill %s: %w", node.UUID, err)
	}
	_ = os.Remove(node.PIDFile)
	return nil
}

// Restart stops and starts one node.
func (r *Runner) Restart(node *config.Node) error {
	if err := r.Stop(node); err != nil {
		return err
	}
	return r.Start(node)
}

// StartAll starts every node in dir and joins the reported results.
func (r *Runner) StartAll(dir string) (string, error) {
	nodes, err := ListNodes(dir)
	if err != nil {
		return "", err
	}
	if len(nodes) == 0 {
		return "no nodes configured", nil
	}

	var failures []string
	for _, node := range nodes {
		if err := r.Start(node); err != nil {
			failures = append(failures, err.Error())
		}
	}

	if len(failures) > 0 {
		return fmt.Sprintf("started %d/%d", len(nodes)-len(failures), len(nodes)), errors.New(strings.Join(failures, "; "))
	}
	return fmt.Sprintf("started %d/%d", len(nodes), len(nodes)), nil
}

// StopAll stops every node in dir.
func (r *Runner) StopAll(dir string) (string, error) {
	nodes, err := ListNodes(dir)
	if err != nil {
		return "", err
	}
	if len(nodes) == 0 {
		return "no nodes configured", nil
	}

	var failures []string
	for _, node := range nodes {
		if err := r.Stop(node); err != nil {
			failures = append(failures, err.Error())
		}
	}

	if len(failures) > 0 {
		return fmt.Sprintf("stopped %d/%d", len(nodes)-len(failures), len(nodes)), errors.New(strings.Join(failures, "; "))
	}
	return fmt.Sprintf("stopped %d/%d", len(nodes), len(nodes)), nil
}
