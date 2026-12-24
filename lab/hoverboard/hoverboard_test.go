package main

import (
	"encoding/binary"
	"net/netip"
	"testing"
	"time"
)

const testWait = 200 * time.Millisecond

// fakePort takes the place of the network interface of a VM.
type fakePort struct {
	outgoing, incoming chan []byte
}

func newFakePort() *fakePort {
	return &fakePort{outgoing: make(chan []byte, 8), incoming: make(chan []byte, 8)}
}

func (p *fakePort) Read(buffer []byte) (int, error) { return copy(buffer, <-p.outgoing), nil }

func (p *fakePort) Write(packet []byte) (int, error) {
	p.incoming <- append([]byte(nil), packet...)
	return len(packet), nil
}

func (p *fakePort) received() bool {
	select {
	case <-p.incoming:
		return true
	case <-time.After(testWait):
		return false
	}
}

func packet(source, destination string, size int) []byte {
	content := make([]byte, size)
	content[0] = 0x45
	binary.BigEndian.PutUint16(content[2:], uint16(size))
	from, to := netip.MustParseAddr(source).As4(), netip.MustParseAddr(destination).As4()
	copy(content[12:], from[:])
	copy(content[16:], to[:])
	return content
}

func startTestLab(t *testing.T) *Lab {
	t.Helper()
	lab, err := NewLab(2, 1000, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		lab.Gateway.conn.Close()
		for _, host := range lab.Hosts {
			host.conn.Close()
		}
	})
	return lab
}

func (l *Lab) attachFake(host int, vni uint32, ip string) *fakePort {
	port, endpoint := newFakePort(), Endpoint{vni, netip.MustParseAddr(ip)}
	l.Gateway.Place(endpoint, l.Hosts[host].address())
	l.Hosts[host].Attach(endpoint, port)
	return port
}

func waitForRoutes(host *VSwitch, want int) bool {
	for deadline := time.Now().Add(testWait); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if host.ExpireRoutes(time.Now()) == want {
			return true
		}
	}
	return false
}

func TestSameAddressInTwoNetworksStaysSeparate(t *testing.T) {
	lab := startTestLab(t)
	sender := lab.attachFake(0, 1, "10.0.0.1")
	own, foreign := lab.attachFake(1, 1, "10.0.0.2"), lab.attachFake(1, 2, "10.0.0.2")
	sender.outgoing <- packet("10.0.0.1", "10.0.0.2", 100)
	if !own.received() {
		t.Error("the VM in the same network got no packet")
	}
	if foreign.received() {
		t.Error("the VM in the other network got the packet")
	}
}

func TestLargeFlowGetsDirectRoute(t *testing.T) {
	lab := startTestLab(t)
	sender, receiver := lab.attachFake(0, 1, "10.0.0.1"), lab.attachFake(1, 1, "10.0.0.2")
	sender.outgoing <- packet("10.0.0.1", "10.0.0.2", 1000)
	if !receiver.received() || !waitForRoutes(lab.Hosts[0], 1) {
		t.Fatal("host 0 got no direct route")
	}
	sender.outgoing <- packet("10.0.0.1", "10.0.0.2", 500)
	if !receiver.received() || lab.Hosts[0].SentDirect.Load() != 500 {
		t.Errorf("direct bytes = %d, expected 500", lab.Hosts[0].SentDirect.Load())
	}
}

func TestSpoofedSourceIsDropped(t *testing.T) {
	lab := startTestLab(t)
	sender, receiver := lab.attachFake(0, 1, "10.0.0.1"), lab.attachFake(1, 1, "10.0.0.2")
	sender.outgoing <- packet("10.0.0.99", "10.0.0.2", 100)
	if receiver.received() || lab.Hosts[0].Spoofed.Load() != 1 {
		t.Error("a packet with a false source address passed")
	}
}

func TestOnlyGatewayCanInstallRoutes(t *testing.T) {
	lab := startTestLab(t)
	victim := Endpoint{1, netip.MustParseAddr("10.0.0.2")}
	attacker := lab.Hosts[1]
	attacker.conn.WriteToUDPAddrPort(encodeRoute(victim, attacker.address()), lab.Hosts[0].address())
	if waitForRoutes(lab.Hosts[0], 1) {
		t.Error("a host accepted a route that did not come from the gateway")
	}
}

func TestIdleRouteExpires(t *testing.T) {
	host := NewVSwitch(nil, netip.AddrPort{}, time.Second)
	target := encodeRoute(Endpoint{1, netip.MustParseAddr("10.0.0.2")}, netip.MustParseAddrPort("127.0.0.1:9"))
	host.install(1, target[headerSize:])
	if left := host.ExpireRoutes(time.Now()); left != 1 {
		t.Errorf("routes = %d, expected 1 before the idle time", left)
	}
	if left := host.ExpireRoutes(time.Now().Add(2 * time.Second)); left != 0 {
		t.Errorf("routes = %d, expected 0 after the idle time", left)
	}
}

func TestReadHeaderRejectsShortFrame(t *testing.T) {
	if _, _, _, err := readHeader([]byte{0, 1}); err == nil {
		t.Error("a frame of 2 bytes was accepted")
	}
}
