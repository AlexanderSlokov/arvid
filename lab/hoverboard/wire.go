package main

import (
	"encoding/binary"
	"fmt"
	"net/netip"
)

// Endpoint identifies one VM. Two tenants can use the same IP address, because
// the virtual network ID (VNI) is part of the identity.
type Endpoint struct {
	VNI uint32
	IP  netip.Addr
}

const (
	kindPacket = 0 // host or gateway -> host: one tenant IP packet
	kindRoute  = 1 // gateway -> host: "send this VM's traffic directly"

	headerSize  = 5 // kind (1 byte) + VNI (4 bytes)
	maxDatagram = 2048
)

// putHeader writes the header into the first bytes of a frame. The caller reads
// the tenant packet into frame[headerSize:], so that no copy is necessary.
func putHeader(frame []byte, kind byte, vni uint32) {
	frame[0] = kind
	binary.BigEndian.PutUint32(frame[1:headerSize], vni)
}

func readHeader(frame []byte) (kind byte, vni uint32, payload []byte, err error) {
	if len(frame) < headerSize {
		return 0, 0, nil, fmt.Errorf("invalid frame of %d bytes, expected %d or more", len(frame), headerSize)
	}
	return frame[0], binary.BigEndian.Uint32(frame[1:headerSize]), frame[headerSize:], nil
}

// packetAddresses reads the addresses of an IPv4 packet.
func packetAddresses(packet []byte) (source, destination netip.Addr, err error) {
	if len(packet) < 20 || packet[0]>>4 != 4 {
		return source, destination, fmt.Errorf("invalid packet of %d bytes, expected IPv4", len(packet))
	}
	source = netip.AddrFrom4([4]byte(packet[12:16]))
	destination = netip.AddrFrom4([4]byte(packet[16:20]))
	return source, destination, nil
}

func encodeRoute(vm Endpoint, host netip.AddrPort) []byte {
	address := vm.IP.As4()
	frame := make([]byte, headerSize, headerSize+32)
	putHeader(frame, kindRoute, vm.VNI)
	frame = append(frame, address[:]...)
	return append(frame, host.String()...)
}

func decodeRoute(vni uint32, payload []byte) (Endpoint, netip.AddrPort, error) {
	if len(payload) < 5 {
		return Endpoint{}, netip.AddrPort{}, fmt.Errorf("invalid route of %d bytes, expected 5 or more", len(payload))
	}
	host, err := netip.ParseAddrPort(string(payload[4:]))
	return Endpoint{vni, netip.AddrFrom4([4]byte(payload[:4]))}, host, err
}
