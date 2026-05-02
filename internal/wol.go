package internal

import (
	"bytes"
	"encoding/hex"
	"net"
)

// BuildMagicPacket creates a 102-byte WOL magic packet for the given MAC.
// Format: 6 bytes of 0xFF + 16 repetitions of the 6-byte MAC address.
func BuildMagicPacket(macStr string) ([]byte, error) {
	mac, err := net.ParseMAC(macStr)
	if err != nil {
		return nil, err
	}

	packet := make([]byte, 102)

	// First 6 bytes: 0xFF
	for i := 0; i < 6; i++ {
		packet[i] = 0xFF
	}

	// Next 16 * 6 bytes: MAC address repeated
	for i := 0; i < 16; i++ {
		copy(packet[6+i*6:], mac)
	}

	return packet, nil
}

// SendWOL sends a WOL magic packet to the specified broadcast address.
// broadcast defaults to "255.255.255.255:9" if empty.
func SendWOL(macStr, broadcast string) error {
	if broadcast == "" {
		broadcast = "255.255.255.255:9"
	}

	packet, err := BuildMagicPacket(macStr)
	if err != nil {
		return err
	}

	conn, err := net.Dial("udp", broadcast)
	if err != nil {
		return err
	}
	defer conn.Close()

	_, err = conn.Write(packet)
	return err
}

// HexDump returns a hex dump of data for logging (uppercase, space-separated).
func HexDump(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	buf := &bytes.Buffer{}
	buf.Grow(len(data) * 3)
	for i, b := range data {
		if i > 0 {
			buf.WriteByte(' ')
		}
		h := hex.EncodeToString([]byte{b})
		buf.WriteString(h)
	}
	return buf.String()
}
