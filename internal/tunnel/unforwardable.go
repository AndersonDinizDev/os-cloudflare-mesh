package tunnel

// unforwardable reports whether a packet cannot cross the tunnel because its
// TTL (IPv4) or Hop Limit (IPv6) is already 1 or less.
func unforwardable(pkt []byte) bool {
	if len(pkt) < 9 {
		return false
	}

	switch pkt[0] >> 4 {
	case 4:
		return pkt[8] <= 1
	case 6:
		return pkt[7] <= 1
	}
	return false
}
