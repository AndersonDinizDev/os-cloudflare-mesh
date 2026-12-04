package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	FileMode        os.FileMode = 0o644
	DefaultInterval             = 5 * time.Second
)

type Report struct {
	UUID          string     `json:"uuid"`
	PID           int        `json:"pid"`
	Interface     string     `json:"interface,omitempty"`
	Connected     bool       `json:"connected"`
	Since         *time.Time `json:"since,omitempty"`
	LastHandshake *time.Time `json:"last_handshake,omitempty"`
	HandshakeMS   int64      `json:"handshake_ms"`
	Sessions      uint64     `json:"sessions"`
	BytesIn       uint64     `json:"bytes_in"`
	BytesOut      uint64     `json:"bytes_out"`
	PacketsIn     uint64     `json:"packets_in"`
	PacketsOut    uint64     `json:"packets_out"`
	LastError     string     `json:"last_error,omitempty"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func Path(dir, uuid string) string {
	return filepath.Join(dir, "cfmesh-"+uuid+".state.json")
}

func Timestamp(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func Write(path string, report Report) error {
	if path == "" {
		return errors.New("state: path is required")
	}
	if report.UpdatedAt.IsZero() {
		report.UpdatedAt = time.Now().UTC()
	}

	data, err := json.Marshal(report)
	if err != nil {
		return fmt.Errorf("state: marshal: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(filepath.Dir(path), ".cfmesh-state-*.tmp")
	if err != nil {
		return fmt.Errorf("state: temp file: %w", err)
	}
	name := tmp.Name()
	defer os.Remove(name)

	if err := tmp.Chmod(FileMode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("state: chmod: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("state: write: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("state: close: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("state: rename: %w", err)
	}
	return nil
}

func Read(path string) (*Report, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- the daemon builds this path under /var/run
	if err != nil {
		return nil, err
	}

	var report Report
	if err := json.Unmarshal(data, &report); err != nil {
		return nil, fmt.Errorf("state: parse %s: %w", path, err)
	}
	return &report, nil
}

func Remove(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

type Writer struct {
	Path     string
	Interval time.Duration
	Snapshot func() Report
	Logf     func(string, ...any)
}

func (w Writer) Run(ctx context.Context) {
	interval := w.Interval
	if interval <= 0 {
		interval = DefaultInterval
	}

	w.write()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.write()
		}
	}
}

func (w Writer) write() {
	if w.Snapshot == nil {
		return
	}
	if err := Write(w.Path, w.Snapshot()); err != nil && w.Logf != nil {
		w.Logf("state: %v", err)
	}
}
