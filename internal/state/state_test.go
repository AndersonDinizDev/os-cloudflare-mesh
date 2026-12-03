package state

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPath(t *testing.T) {
	got := Path("/var/run", "node-lab")
	want := filepath.Join("/var/run", "cfmesh-node-lab.state.json")
	if got != want {
		t.Errorf("Path() = %q, want %q", got, want)
	}
}

func TestWriteReadRoundtrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cfmesh-node.state.json")
	since := time.Now().UTC().Add(-time.Minute).Truncate(time.Second)
	handshake := since.Add(30 * time.Second)

	want := Report{
		UUID:          "node-lab",
		PID:           4242,
		Interface:     "cfm0",
		Connected:     true,
		Since:         &since,
		LastHandshake: &handshake,
		HandshakeMS:   17,
		Sessions:      2,
		BytesIn:       1024,
		BytesOut:      2048,
		PacketsIn:     8,
		PacketsOut:    16,
	}

	if err := Write(path, want); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat() error = %v", err)
	}
	if got := info.Mode().Perm(); got != FileMode {
		t.Errorf("Write() mode = %o, want %o", got, FileMode)
	}

	got, err := Read(path)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if got.UUID != want.UUID || got.PID != want.PID || got.Interface != want.Interface {
		t.Errorf("Read() = %+v, want %+v", got, want)
	}
	if !got.Connected || got.HandshakeMS != want.HandshakeMS || got.BytesIn != want.BytesIn {
		t.Errorf("Read() counters = %+v, want %+v", got, want)
	}
	if got.Since == nil || !got.Since.Equal(since) {
		t.Errorf("Read() Since = %v, want %v", got.Since, since)
	}
	if got.UpdatedAt.IsZero() {
		t.Error("Write() did not set UpdatedAt")
	}
}

func TestWriteRequiresPath(t *testing.T) {
	if err := Write("", Report{}); err == nil {
		t.Fatal("Write() accepted an empty path")
	}
}

func TestReadMissing(t *testing.T) {
	_, err := Read(filepath.Join(t.TempDir(), "missing.json"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Read() error = %v, want fs.ErrNotExist", err)
	}
}

func TestReadInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := Read(path)
	if err == nil {
		t.Fatal("Read() accepted invalid JSON")
	}
	if !strings.Contains(err.Error(), path) {
		t.Errorf("Read() error = %v, want the file name", err)
	}
}

func TestRemoveMissing(t *testing.T) {
	if err := Remove(filepath.Join(t.TempDir(), "missing.json")); err != nil {
		t.Errorf("Remove(missing) = %v, want nil", err)
	}
}

func TestWriterRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cfmesh-node.state.json")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var calls atomic.Int64
	started := make(chan struct{})
	var closed atomic.Bool

	writer := Writer{
		Path:     path,
		Interval: time.Hour,
		Snapshot: func() Report {
			if closed.CompareAndSwap(false, true) {
				close(started)
			}
			calls.Add(1)
			return Report{UUID: "node-lab", Connected: true}
		},
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		writer.Run(ctx)
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Writer.Run() did not write on start")
	}

	var report *Report
	var err error
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		report, err = Read(path)
		if err == nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if !report.Connected {
		t.Errorf("Read() Connected = false, want true")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Writer.Run() did not stop after cancel")
	}

	if got := calls.Load(); got != 1 {
		t.Errorf("Snapshot() calls = %d, want 1", got)
	}
}

func TestTimestamp(t *testing.T) {
	if Timestamp(time.Time{}) != nil {
		t.Error("Timestamp(zero) != nil")
	}

	now := time.Now()
	got := Timestamp(now)
	if got == nil || !got.Equal(now) {
		t.Errorf("Timestamp(now) = %v, want %v", got, now)
	}
}
