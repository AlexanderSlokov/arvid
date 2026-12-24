package main

import (
	"io"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

type directRoute struct {
	host     netip.AddrPort
	lastUsed atomic.Int64
}

// VSwitch is the network of one host. It starts with no routes and sends all
// unknown traffic to the gateway.
type VSwitch struct {
	conn    *net.UDPConn
	gateway netip.AddrPort
	idle    time.Duration

	SentDirect  atomic.Int64
	SentGateway atomic.Int64
	Spoofed     atomic.Int64

	mu     sync.RWMutex
	ports  map[Endpoint]io.Writer
	routes map[Endpoint]*directRoute
}

// NewVSwitch makes the switch of one host. A direct route ends after it is not
// used for the idle time.
//
//	host := NewVSwitch(conn, gatewayAddress, 2*time.Second)
func NewVSwitch(conn *net.UDPConn, gateway netip.AddrPort, idle time.Duration) *VSwitch {
	return &VSwitch{
		conn: conn, gateway: gateway, idle: idle,
		ports: map[Endpoint]io.Writer{}, routes: map[Endpoint]*directRoute{},
	}
}

// Attach connects one VM and forwards its packets until the port closes.
func (s *VSwitch) Attach(vm Endpoint, port io.ReadWriter) {
	s.mu.Lock()
	s.ports[vm] = port
	s.mu.Unlock()
	go s.servePort(vm, port)
}

func (s *VSwitch) servePort(vm Endpoint, port io.Reader) {
	frame := make([]byte, maxDatagram)
	for {
		size, err := port.Read(frame[headerSize:])
		if err != nil {
			return
		}
		s.send(vm, frame[:headerSize+size])
	}
}

func (s *VSwitch) send(vm Endpoint, frame []byte) {
	packet := frame[headerSize:]
	source, destination, err := packetAddresses(packet)
	if err != nil {
		return
	}
	// The VNI comes from the port and not from the VM. The source check stops a
	// VM that uses the address of a different VM in the same network.
	if source != vm.IP {
		s.Spoofed.Add(1)
		return
	}
	putHeader(frame, kindPacket, vm.VNI)
	target := Endpoint{vm.VNI, destination}
	if s.deliver(target, packet) {
		return
	}
	host, counter := s.nextHop(target)
	counter.Add(int64(len(packet)))
	s.conn.WriteToUDPAddrPort(frame, host)
}

func (s *VSwitch) deliver(target Endpoint, packet []byte) bool {
	s.mu.RLock()
	port, local := s.ports[target]
	s.mu.RUnlock()
	if local {
		port.Write(packet)
	}
	return local
}

func (s *VSwitch) nextHop(target Endpoint) (netip.AddrPort, *atomic.Int64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	route, exists := s.routes[target]
	if !exists {
		return s.gateway, &s.SentGateway
	}
	route.lastUsed.Store(time.Now().UnixNano())
	return route.host, &s.SentDirect
}

// ServeUnderlay receives frames from the gateway and from other hosts.
func (s *VSwitch) ServeUnderlay() {
	frame := make([]byte, maxDatagram)
	for {
		size, sender, err := s.conn.ReadFromUDPAddrPort(frame)
		if err != nil {
			return
		}
		s.receive(frame[:size], sender)
	}
}

func (s *VSwitch) receive(frame []byte, sender netip.AddrPort) {
	kind, vni, payload, err := readHeader(frame)
	if err != nil {
		return
	}
	// Only the gateway can change routes.
	if kind == kindRoute && sender == s.gateway {
		s.install(vni, payload)
		return
	}
	if kind != kindPacket {
		return
	}
	if _, destination, err := packetAddresses(payload); err == nil {
		s.deliver(Endpoint{vni, destination}, payload)
	}
}

func (s *VSwitch) install(vni uint32, payload []byte) {
	target, host, err := decodeRoute(vni, payload)
	if err != nil {
		return
	}
	route := &directRoute{host: host}
	route.lastUsed.Store(time.Now().UnixNano())
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routes[target] = route
}

// ExpireRoutes removes the routes that are idle, and returns the number that stay.
func (s *VSwitch) ExpireRoutes(now time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	for target, route := range s.routes {
		if now.UnixNano()-route.lastUsed.Load() > int64(s.idle) {
			delete(s.routes, target)
		}
	}
	return len(s.routes)
}

func (s *VSwitch) address() netip.AddrPort {
	return s.conn.LocalAddr().(*net.UDPAddr).AddrPort()
}
