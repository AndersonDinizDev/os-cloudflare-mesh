package tunnel

import (
	"context"
	"encoding/binary"
	"net/netip"
	"time"
)

const probeDestination = "162.159.197.4"

func sendProbe(conn Conn, localV4 string) {
	packet := probePacket(localV4)
	if packet == nil {
		return
	}

	buffer := make([]byte, DatagramHeadroom+len(packet))
	copy(buffer[DatagramHeadroom:], packet)
	_, _ = conn.WritePacketBuffer(buffer, DatagramHeadroom, len(packet))
}

func probeLoop(ctx context.Context, conn Conn, localV4 string, interval time.Duration) {
	if localV4 == "" {
		return
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			sendProbe(conn, localV4)
		}
	}
}

func probePacket(localV4 string) []byte {
	source, err := netip.ParseAddr(localV4)
	if err != nil || !source.Is4() {
		return nil
	}
	destination := netip.MustParseAddr(probeDestination)

	const (
		ipHeader   = 20
		icmpHeader = 8
		payload    = 8
		total      = ipHeader + icmpHeader + payload
	)

	packet := make([]byte, total)
	packet[0] = 0x45
	binary.BigEndian.PutUint16(packet[2:4], uint16(total))
	packet[8] = 64
	packet[9] = 1
	copy(packet[12:16], source.AsSlice())
	copy(packet[16:20], destination.AsSlice())
	binary.BigEndian.PutUint16(packet[10:12], headerChecksum(packet[:ipHeader]))

	packet[20] = 8
	binary.BigEndian.PutUint16(packet[24:26], 0x1234)
	binary.BigEndian.PutUint16(packet[26:28], 1)
	binary.BigEndian.PutUint16(packet[22:24], headerChecksum(packet[ipHeader:]))

	return packet
}

func headerChecksum(header []byte) uint16 {
	var sum uint32
	for i := 0; i+1 < len(header); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(header[i:]))
	}
	if len(header)%2 != 0 {
		sum += uint32(header[len(header)-1]) << 8
	}
	for sum>>16 != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return ^uint16(sum)
}
