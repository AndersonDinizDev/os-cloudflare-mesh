package tunnel

import "testing"

func ipv4Packet(ttl byte) []byte {
	pkt := make([]byte, 20)
	pkt[0] = 0x45 // version 4, IHL 5
	pkt[8] = ttl
	pkt[9] = 6 // TCP
	return pkt
}

func ipv6Packet(hopLimit byte) []byte {
	pkt := make([]byte, 40)
	pkt[0] = 0x60 // version 6
	pkt[7] = hopLimit
	pkt[6] = 6
	return pkt
}

func TestUnforwardable(t *testing.T) {
	cases := []struct {
		name string
		pkt  []byte
		want bool
	}{
		{"ipv4 ttl 0", ipv4Packet(0), true},
		{"ipv4 ttl 1", ipv4Packet(1), true},
		{"ipv4 ttl 2", ipv4Packet(2), false},
		{"ipv4 ttl 64", ipv4Packet(64), false},
		{"ipv6 hop 0", ipv6Packet(0), true},
		{"ipv6 hop 1", ipv6Packet(1), true},
		{"ipv6 hop 2", ipv6Packet(2), false},
		{"ipv6 hop 255", ipv6Packet(255), false},
		{"too short", []byte{0x45, 0, 0}, false},
		{"empty", nil, false},
		{"unknown version", []byte{0x50, 0, 0, 0, 0, 0, 0, 0, 2}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := unforwardable(tc.pkt); got != tc.want {
				t.Errorf("unforwardable() = %v, want %v", got, tc.want)
			}
		})
	}
}
