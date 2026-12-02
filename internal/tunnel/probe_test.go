package tunnel

import (
	"encoding/binary"
	"testing"
)

func TestProbePacket(t *testing.T) {
	packet := probePacket("100.96.0.15")
	if len(packet) != 36 {
		t.Fatalf("len = %d, want 36", len(packet))
	}
	if packet[0] != 0x45 || packet[9] != 1 {
		t.Errorf("packet header = %x, want IPv4 header 0x45 and protocol 1", packet[:20])
	}
	if binary.BigEndian.Uint16(packet[2:4]) != 36 {
		t.Errorf("packet total length = %d, want 36", binary.BigEndian.Uint16(packet[2:4]))
	}
	if got := headerChecksum(packet[:20]); got != 0 {
		t.Errorf("IP checksum verifies to %#x, want 0", got)
	}
	if got := headerChecksum(packet[20:]); got != 0 {
		t.Errorf("ICMP checksum verifies to %#x, want 0", got)
	}
	if packet[20] != 8 {
		t.Errorf("ICMP type = %d, want echo request", packet[20])
	}
	if packet[12] != 100 || packet[13] != 96 || packet[14] != 0 || packet[15] != 15 {
		t.Errorf("packet source = %v, want %v", packet[12:16], []byte{100, 96, 0, 15})
	}
	if packet[16] != 162 || packet[17] != 159 || packet[18] != 197 || packet[19] != 4 {
		t.Errorf("packet destination = %v, want %v", packet[16:20], []byte{162, 159, 197, 4})
	}
}

func TestProbePacketNeedsIPv4(t *testing.T) {
	if packet := probePacket(""); packet != nil {
		t.Errorf("len(probePacket(\"\")) = %d, want 0", len(packet))
	}
	if packet := probePacket("2606:4700:cf1:1000::f"); packet != nil {
		t.Errorf("len(probePacket(IPv6)) = %d, want 0", len(packet))
	}
}
