package tunnel

import (
	"context"
	"fmt"
	"time"
)

// Maintain keeps one tunnel up until the context is cancelled.
func Maintain(ctx context.Context, cfg Config) error {
	cfg.applyDefaults()
	if err := cfg.validate(); err != nil {
		return err
	}

	delay := cfg.InitialDelay

	for {
		if err := ctx.Err(); err != nil {
			return nil
		}

		start := time.Now()
		conn, err := cfg.Dialer.Dial(ctx)
		if err != nil {
			cfg.Stats.markError(err)
			cfg.Logf("dial failed: %v (retrying in %s)", err, delay)
			if sleep(ctx, delay) != nil {
				return nil
			}
			delay = nextDelay(delay, cfg.MaxDelay)
			continue
		}

		cfg.Stats.markConnected(time.Since(start))
		cfg.Logf("tunnel connected")
		delay = cfg.InitialDelay

		probeCtx, stopProbe := context.WithCancel(ctx)
		sendProbe(conn, cfg.LocalV4)
		go probeLoop(probeCtx, conn, cfg.LocalV4, cfg.ProbeInterval)

		err = pump(ctx, &cfg, conn)
		stopProbe()
		_ = conn.Close()
		cfg.Stats.markDisconnected()

		if ctx.Err() != nil {
			return nil
		}

		cfg.Stats.markError(err)
		cfg.Logf("tunnel lost: %v (reconnecting in %s)", err, delay)
		if sleep(ctx, delay) != nil {
			return nil
		}
		delay = nextDelay(delay, cfg.MaxDelay)
	}
}

func pump(ctx context.Context, cfg *Config, conn Conn) error {
	pumpCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	errCh := make(chan error, 2)

	go func() {
		if err := pumpToTunnel(pumpCtx, cfg, conn); err != nil {
			errCh <- err
		}
	}()
	go func() {
		if err := pumpToDevice(pumpCtx, cfg, conn); err != nil {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-pumpCtx.Done():
		return pumpCtx.Err()
	}
}

func pumpToTunnel(ctx context.Context, cfg *Config, conn Conn) error {
	buf := make([]byte, cfg.MTU+DatagramHeadroom)

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		n, err := cfg.Device.Read(buf[DatagramHeadroom:])
		if err != nil {
			return fmt.Errorf("read device: %w", err)
		}
		if n <= 0 {
			continue
		}

		packet := buf[DatagramHeadroom : DatagramHeadroom+n]
		if unforwardable(packet) {
			continue
		}

		icmp, err := conn.WritePacketBuffer(buf, DatagramHeadroom, n)
		if err != nil {
			return fmt.Errorf("write tunnel: %w", err)
		}
		cfg.Stats.addOutbound(n)
		if len(icmp) > 0 {
			if err := cfg.Device.Write(icmp); err != nil {
				return fmt.Errorf("write device (icmp): %w", err)
			}
		}
	}
}

func pumpToDevice(ctx context.Context, cfg *Config, conn Conn) error {
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		packet, err := conn.ReadPacketZeroCopy(true)
		if err != nil {
			return fmt.Errorf("read tunnel: %w", err)
		}
		if len(packet) == 0 {
			continue
		}

		cfg.Stats.addInbound(len(packet))
		if err := cfg.Device.Write(packet); err != nil {
			return fmt.Errorf("write device: %w", err)
		}
	}
}

func nextDelay(current, max time.Duration) time.Duration {
	next := current * 2
	if next > max {
		return max
	}
	return next
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}

	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
