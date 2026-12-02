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
		t.Errorf("header = %x", packet[:20])
	}
	if binary.BigEndian.Uint16(packet[2:4]) != 36 {
		t.Errorf("total length = %d", binary.BigEndian.Uint16(packet[2:4]))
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
		t.Errorf("source = %v", packet[12:16])
	}
	if packet[16] != 162 || packet[17] != 159 || packet[18] != 197 || packet[19] != 4 {
		t.Errorf("destination = %v", packet[16:20])
	}
}

func TestProbePacketNeedsIPv4(t *testing.T) {
	if packet := probePacket(""); packet != nil {
		t.Errorf("empty source produced %d bytes", len(packet))
	}
	if packet := probePacket("2606:4700:cf1:1000::f"); packet != nil {
		t.Errorf("IPv6 source produced %d bytes", len(packet))
	}
}
