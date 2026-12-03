package tunnel

import (
	"sync/atomic"
	"time"
)

// Stats holds the counters reported to telemetry. All methods are safe for
// concurrent use and tolerate a nil receiver.
type Stats struct {
	connected  atomic.Bool
	since      atomic.Int64
	handshake  atomic.Int64
	latency    atomic.Int64
	sessions   atomic.Uint64
	bytesIn    atomic.Uint64
	bytesOut   atomic.Uint64
	packetsIn  atomic.Uint64
	packetsOut atomic.Uint64
	lastError  atomic.Pointer[string]
}

// Snapshot is a consistent copy of the counters at one point in time.
type Snapshot struct {
	Connected     bool
	Since         time.Time
	LastHandshake time.Time
	HandshakeMS   int64
	Sessions      uint64
	BytesIn       uint64
	BytesOut      uint64
	PacketsIn     uint64
	PacketsOut    uint64
	LastError     string
}

// Snapshot returns the current counters.
func (s *Stats) Snapshot() Snapshot {
	if s == nil {
		return Snapshot{}
	}

	return Snapshot{
		Connected:     s.connected.Load(),
		Since:         fromMillis(s.since.Load()),
		LastHandshake: fromMillis(s.handshake.Load()),
		HandshakeMS:   s.latency.Load(),
		Sessions:      s.sessions.Load(),
		BytesIn:       s.bytesIn.Load(),
		BytesOut:      s.bytesOut.Load(),
		PacketsIn:     s.packetsIn.Load(),
		PacketsOut:    s.packetsOut.Load(),
		LastError:     stringValue(s.lastError.Load()),
	}
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (s *Stats) markError(err error) {
	if s == nil || err == nil {
		return
	}
	message := err.Error()
	s.lastError.Store(&message)
}

func (s *Stats) markConnected(latency time.Duration) {
	if s == nil {
		return
	}

	now := time.Now()
	s.lastError.Store(nil)
	s.connected.Store(true)
	s.since.Store(now.UnixMilli())
	s.handshake.Store(now.UnixMilli())
	s.sessions.Add(1)
	s.latency.Store(latency.Milliseconds())
}

func (s *Stats) markDisconnected() {
	if s == nil {
		return
	}
	s.connected.Store(false)
}

func (s *Stats) addInbound(n int) {
	if s == nil || n <= 0 {
		return
	}
	s.packetsIn.Add(1)
	s.bytesIn.Add(uint64(n))
}

func (s *Stats) addOutbound(n int) {
	if s == nil || n <= 0 {
		return
	}
	s.packetsOut.Add(1)
	s.bytesOut.Add(uint64(n))
}

func fromMillis(value int64) time.Time {
	if value == 0 {
		return time.Time{}
	}
	return time.UnixMilli(value)
}
