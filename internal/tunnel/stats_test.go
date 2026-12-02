package tunnel

import (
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
		t.Error("Connected = false")
	}
	if snapshot.BytesIn != 100 || snapshot.PacketsIn != 1 {
		t.Errorf("inbound = %d bytes / %d packets", snapshot.BytesIn, snapshot.PacketsIn)
	}
	if snapshot.BytesOut != 50 || snapshot.PacketsOut != 1 {
		t.Errorf("outbound = %d bytes / %d packets", snapshot.BytesOut, snapshot.PacketsOut)
	}
	if snapshot.HandshakeMS != 12 || snapshot.Sessions != 1 {
		t.Errorf("handshake = %d ms / %d sessions", snapshot.HandshakeMS, snapshot.Sessions)
	}

	stats.markDisconnected()
	if stats.Snapshot().Connected {
		t.Error("Connected stayed true after disconnect")
	}
}
