package tunnel

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"
)

// fakeDevice feeds packets into the pump and records what the tunnel writes back.
type fakeDevice struct {
	mu      sync.Mutex
	inbox   chan []byte
	outbox  chan []byte
	closeCh chan struct{}
	once    sync.Once
}

func newFakeDevice() *fakeDevice {
	return &fakeDevice{
		inbox:   make(chan []byte, 8),
		outbox:  make(chan []byte, 8),
		closeCh: make(chan struct{}),
	}
}

func (d *fakeDevice) push(pkt []byte) { d.inbox <- pkt }

func (d *fakeDevice) Read(buf []byte) (int, error) {
	select {
	case pkt := <-d.inbox:
		return copy(buf, pkt), nil
	case <-d.closeCh:
		return 0, io.EOF
	}
}

func (d *fakeDevice) Write(pkt []byte) error {
	cp := make([]byte, len(pkt))
	copy(cp, pkt)
	d.outbox <- cp
	return nil
}

func (d *fakeDevice) Close() { d.once.Do(func() { close(d.closeCh) }) }

// fakeConn records packets written to the tunnel and can deliver packets back.
type fakeConn struct {
	written chan []byte
	toRead  chan []byte
	readErr error

	mu     sync.Mutex
	closed bool
}

func newFakeConn() *fakeConn {
	return &fakeConn{
		written: make(chan []byte, 8),
		toRead:  make(chan []byte, 8),
	}
}

func (c *fakeConn) WritePacketBuffer(buf []byte, offset, n int) ([]byte, error) {
	cp := make([]byte, n)
	copy(cp, buf[offset:offset+n])
	c.written <- cp
	return nil, nil
}

func (c *fakeConn) ReadPacketZeroCopy(bool) ([]byte, error) {
	pkt, ok := <-c.toRead
	if !ok {
		if c.readErr != nil {
			return nil, c.readErr
		}
		return nil, io.EOF
	}
	return pkt, nil
}

func (c *fakeConn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.closed = true
		close(c.toRead)
	}
	return nil
}

// fakeDialer fails a number of times before handing out connections.
type fakeDialer struct {
	mu        sync.Mutex
	failures  int
	conns     []Conn
	attempts  int
	lastError error
}

func (d *fakeDialer) Dial(context.Context) (Conn, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.attempts++
	if d.attempts <= d.failures {
		d.lastError = errors.New("simulated dial failure")
		return nil, d.lastError
	}
	if len(d.conns) == 0 {
		d.lastError = errors.New("no more connections")
		return nil, d.lastError
	}

	conn := d.conns[0]
	d.conns = d.conns[1:]
	return conn, nil
}

func (d *fakeDialer) attemptCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.attempts
}

func testConfig(dialer Dialer, dev Device) Config {
	return Config{
		Dialer:       dialer,
		Device:       dev,
		MTU:          1300,
		InitialDelay: 5 * time.Millisecond,
		MaxDelay:     20 * time.Millisecond,
	}
}

func TestMaintainForwardsPacket(t *testing.T) {
	dev := newFakeDevice()
	defer dev.Close()
	conn := newFakeConn()
	dialer := &fakeDialer{conns: []Conn{conn}}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() { errCh <- Maintain(ctx, testConfig(dialer, dev)) }()

	packet := ipv4Packet(64)
	dev.push(packet)

	select {
	case got := <-conn.written:
		if !bytes.Equal(got, packet) {
			t.Fatalf("forwarded packet differs: %x != %x", got, packet)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("packet was not forwarded to the tunnel")
	}

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Maintain() = %v, want nil", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Maintain did not stop after cancel")
	}
}

func TestMaintainDropsUnforwardable(t *testing.T) {
	dev := newFakeDevice()
	defer dev.Close()
	conn := newFakeConn()
	dialer := &fakeDialer{conns: []Conn{conn}}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() { _ = Maintain(ctx, testConfig(dialer, dev)) }()

	dev.push(ipv6Packet(1)) // link-local ND, must be dropped
	dev.push(ipv4Packet(1)) // same for IPv4 TTL 1

	select {
	case pkt := <-conn.written:
		t.Fatalf("unforwardable packet reached the tunnel: %x", pkt)
	case <-time.After(300 * time.Millisecond):
	}

	// The pump must still forward the next valid packet.
	packet := ipv4Packet(64)
	dev.push(packet)

	select {
	case got := <-conn.written:
		if !bytes.Equal(got, packet) {
			t.Fatalf("unexpected packet: %x", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pump stopped forwarding after dropping unforwardable packets")
	}
}

func TestMaintainWritesInboundPacketToDevice(t *testing.T) {
	dev := newFakeDevice()
	defer dev.Close()
	conn := newFakeConn()
	dialer := &fakeDialer{conns: []Conn{conn}}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() { _ = Maintain(ctx, testConfig(dialer, dev)) }()

	packet := ipv4Packet(64)
	conn.toRead <- packet

	select {
	case got := <-dev.outbox:
		if !bytes.Equal(got, packet) {
			t.Fatalf("inbound packet differs: %x", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("inbound packet was not written to the device")
	}
}

func TestMaintainRetriesDial(t *testing.T) {
	dev := newFakeDevice()
	defer dev.Close()
	conn := newFakeConn()
	dialer := &fakeDialer{failures: 2, conns: []Conn{conn}}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	go func() { _ = Maintain(ctx, testConfig(dialer, dev)) }()

	deadline := time.After(1500 * time.Millisecond)
	for dialer.attemptCount() < 3 {
		select {
		case <-deadline:
			t.Fatalf("dial attempts = %d, want at least 3", dialer.attemptCount())
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestMaintainReconnectsAfterDrop(t *testing.T) {
	dev := newFakeDevice()
	defer dev.Close()

	first := newFakeConn()
	first.readErr = errors.New("connection dropped")
	second := newFakeConn()

	dialer := &fakeDialer{conns: []Conn{first, second}}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	go func() { _ = Maintain(ctx, testConfig(dialer, dev)) }()

	// Closing the read side forces a reconnect.
	_ = first.Close()

	deadline := time.After(1500 * time.Millisecond)
	for dialer.attemptCount() < 2 {
		select {
		case <-deadline:
			t.Fatalf("dial attempts = %d, want at least 2", dialer.attemptCount())
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestMaintainRequiresDialerDeviceAndMTU(t *testing.T) {
	if err := Maintain(context.Background(), Config{}); !errors.Is(err, ErrNoDialer) {
		t.Errorf("Maintain() = %v, want ErrNoDialer", err)
	}
	if err := Maintain(context.Background(), Config{Dialer: &fakeDialer{}}); !errors.Is(err, ErrNoDevice) {
		t.Errorf("Maintain() = %v, want ErrNoDevice", err)
	}

	dev := newFakeDevice()
	defer dev.Close()
	if err := Maintain(context.Background(), Config{Dialer: &fakeDialer{}, Device: dev}); !errors.Is(err, ErrNoMTU) {
		t.Errorf("Maintain() = %v, want ErrNoMTU", err)
	}
}

func TestNextDelay(t *testing.T) {
	cases := []struct {
		current, max, want time.Duration
	}{
		{5 * time.Second, 60 * time.Second, 10 * time.Second},
		{40 * time.Second, 60 * time.Second, 60 * time.Second},
		{60 * time.Second, 60 * time.Second, 60 * time.Second},
	}
	for _, tc := range cases {
		if got := nextDelay(tc.current, tc.max); got != tc.want {
			t.Errorf("nextDelay(%s, %s) = %s, want %s", tc.current, tc.max, got, tc.want)
		}
	}
}
