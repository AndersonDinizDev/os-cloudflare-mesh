package tunnel

import (
	"errors"
	"testing"
	"time"
)

func TestStatsSnapshot(t *testing.T) {
	var nilStats *Stats
	if got := nilStats.Snapshot(); got != (Snapshot{}) {
		t.Errorf("nil Snapshot() = %+v, want zero value", got)
	}

	stats := &Stats{}
	stats.addInbound(100)
	stats.addOutbound(50)
	stats.markConnected(12 * time.Millisecond)

	snapshot := stats.Snapshot()
	if !snapshot.Connected {
		t.Error("Connected = false, want true")
	}
	if snapshot.BytesIn != 100 || snapshot.PacketsIn != 1 {
		t.Errorf("BytesIn/PacketsIn = %d/%d, want 100/1", snapshot.BytesIn, snapshot.PacketsIn)
	}
	if snapshot.BytesOut != 50 || snapshot.PacketsOut != 1 {
		t.Errorf("BytesOut/PacketsOut = %d/%d, want 50/1", snapshot.BytesOut, snapshot.PacketsOut)
	}
	if snapshot.HandshakeMS != 12 || snapshot.Sessions != 1 {
		t.Errorf("HandshakeMS/Sessions = %d/%d, want 12/1", snapshot.HandshakeMS, snapshot.Sessions)
	}

	stats.markDisconnected()
	if stats.Snapshot().Connected {
		t.Error("Connected = true after disconnect, want false")
	}
}

func TestStatsLastError(t *testing.T) {
	stats := &Stats{}
	stats.markError(errors.New("dial failed"))

	if got := stats.Snapshot().LastError; got != "dial failed" {
		t.Errorf("LastError = %q, want %q", got, "dial failed")
	}

	stats.markError(nil)
	if got := stats.Snapshot().LastError; got != "dial failed" {
		t.Errorf("markError(nil) changed LastError to %q", got)
	}

	stats.markConnected(time.Millisecond)
	if got := stats.Snapshot().LastError; got != "" {
		t.Errorf("LastError after connect = %q, want empty", got)
	}
}
