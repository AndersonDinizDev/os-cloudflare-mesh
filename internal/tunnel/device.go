// Package tunnel implements the MASQUE/Connect-IP client and the packet pump.
package tunnel

import (
	"context"
	"errors"
	"time"
)

// Configuration errors returned by Maintain.
var (
	ErrNoDialer   = errors.New("tunnel: dialer is required")
	ErrNoDevice   = errors.New("tunnel: device is required")
	ErrNoMTU      = errors.New("tunnel: mtu is required")
	ErrNoEndpoint = errors.New("tunnel: no endpoint configured")
)

// Device is the TUN interface the tunnel reads from and writes to.
type Device interface {
	Read(buf []byte) (int, error)
	Write(pkt []byte) error
}

// Conn is one established Connect-IP connection.
type Conn interface {
	WritePacketBuffer(buf []byte, offset, n int) ([]byte, error)
	ReadPacketZeroCopy(blocking bool) ([]byte, error)
	Close() error
}

// Dialer establishes a Connect-IP connection.
type Dialer interface {
	Dial(ctx context.Context) (Conn, error)
}

// DatagramHeadroom is the space reserved before the packet in the write buffer.
const DatagramHeadroom = 1

const (
	// DefaultInitialDelay is the first reconnect delay after a failure.
	DefaultInitialDelay = 5 * time.Second

	// DefaultMaxDelay caps the reconnect backoff.
	DefaultMaxDelay = 60 * time.Second

	// DefaultProbeInterval keeps the node connection alive: the edge drops it
	// when the session carries no packet for about half a minute.
	DefaultProbeInterval = 15 * time.Second
)

// Config describes one tunnel to maintain.
type Config struct {
	Dialer          Dialer
	Device          Device
	Stats           *Stats
	LocalV4         string
	ProbeInterval   time.Duration
	MTU             int
	InitialDelay    time.Duration
	MaxDelay        time.Duration
	AlwaysReconnect bool

	// Logf receives human readable progress messages. A nil Logf discards them.
	Logf func(format string, args ...any)
}

func (c *Config) applyDefaults() {
	if c.InitialDelay <= 0 {
		c.InitialDelay = DefaultInitialDelay
	}
	if c.MaxDelay <= 0 {
		c.MaxDelay = DefaultMaxDelay
	}
	if c.ProbeInterval <= 0 {
		c.ProbeInterval = DefaultProbeInterval
	}
	if c.Logf == nil {
		c.Logf = func(string, ...any) {}
	}
}

func (c *Config) validate() error {
	if c.Dialer == nil {
		return ErrNoDialer
	}
	if c.Device == nil {
		return ErrNoDevice
	}
	if c.MTU <= 0 {
		return ErrNoMTU
	}
	return nil
}
