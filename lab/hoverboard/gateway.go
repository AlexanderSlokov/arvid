package main

import (
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

type flow struct {
	from, to Endpoint
}

type flowWindow struct {
	started time.Time
	bytes   int
}

// Gateway is the hoverboard. It is the only component that knows where every VM
// is. It carries small flows itself, and gives a host a direct route only when a
// flow becomes large. Thus, a host does not need a route to each VM.
type Gateway struct {
	conn *net.UDPConn
	// OffloadBytes is the size that a flow must reach in one Window to get a
	// direct route. Zero turns off direct routes.
	OffloadBytes int
	Window       time.Duration

	Forwarded atomic.Int64
	Dropped   atomic.Int64

	mu       sync.RWMutex
	location map[Endpoint]netip.AddrPort
	// windows belongs to the Serve goroutine and needs no lock. A real gateway
	// must also remove old entries; this lab does not run long enough.
	windows map[flow]*flowWindow
}

// NewGateway makes a gateway on one UDP socket.
//
//	gateway := NewGateway(conn, 1<<20, time.Second)
func NewGateway(conn *net.UDPConn, offloadBytes int, window time.Duration) *Gateway {
	return &Gateway{
		conn: conn, OffloadBytes: offloadBytes, Window: window,
		location: map[Endpoint]netip.AddrPort{}, windows: map[flow]*flowWindow{},
	}
}

// Place records the host of a VM. This is the full cost of adding a VM: one
// write in one location, and not one write for each host.
func (g *Gateway) Place(vm Endpoint, host netip.AddrPort) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.location[vm] = host
}

// Serve forwards packets until the socket closes.
func (g *Gateway) Serve() {
	frame := make([]byte, maxDatagram)
	for {
		size, sender, err := g.conn.ReadFromUDPAddrPort(frame)
		if err != nil {
			return
		}
		if !g.forward(frame[:size], sender) {
			g.Dropped.Add(1)
		}
	}
}

func (g *Gateway) forward(frame []byte, sender netip.AddrPort) bool {
	kind, vni, packet, err := readHeader(frame)
	if err != nil || kind != kindPacket {
		return false
	}
	source, destination, err := packetAddresses(packet)
	if err != nil {
		return false
	}
	target := Endpoint{vni, destination}
	g.mu.RLock()
	host, known := g.location[target]
	g.mu.RUnlock()
	if !known {
		return false
	}
	if g.becameLarge(flow{Endpoint{vni, source}, target}, len(packet), time.Now()) {
		g.conn.WriteToUDPAddrPort(encodeRoute(target, host), sender)
	}
	g.Forwarded.Add(int64(len(packet)))
	_, err = g.conn.WriteToUDPAddrPort(frame, host)
	return err == nil
}

func (g *Gateway) becameLarge(key flow, size int, now time.Time) bool {
	if g.OffloadBytes == 0 {
		return false
	}
	window := g.windows[key]
	if window == nil || now.Sub(window.started) > g.Window {
		window = &flowWindow{started: now}
		g.windows[key] = window
	}
	window.bytes += size
	if window.bytes < g.OffloadBytes {
		return false
	}
	// Start again, so that the route is sent again if the first message is lost.
	window.bytes = 0
	return true
}
