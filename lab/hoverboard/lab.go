package main

import (
	"fmt"
	"io"
	"net"
	"net/netip"
	"slices"
	"time"
)

const (
	echoPort = 7
	sinkPort = 9
	namePort = 13
)

// Lab is a small cloud: one gateway, some hosts, and VMs on the hosts.
type Lab struct {
	Gateway *Gateway
	Hosts   []*VSwitch
}

func listenUnderlay() (*net.UDPConn, netip.AddrPort, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return nil, netip.AddrPort{}, err
	}
	conn.SetReadBuffer(4 << 20)
	return conn, conn.LocalAddr().(*net.UDPAddr).AddrPort(), nil
}

// NewLab starts the gateway and the hosts.
//
//	lab, err := NewLab(3, 1<<20, 2*time.Second)
func NewLab(hostCount, offloadBytes int, idle time.Duration) (*Lab, error) {
	conn, address, err := listenUnderlay()
	if err != nil {
		return nil, err
	}
	lab := &Lab{Gateway: NewGateway(conn, offloadBytes, time.Second)}
	go lab.Gateway.Serve()
	for range hostCount {
		hostConn, _, err := listenUnderlay()
		if err != nil {
			return nil, err
		}
		host := NewVSwitch(hostConn, address, idle)
		go host.ServeUnderlay()
		lab.Hosts = append(lab.Hosts, host)
	}
	return lab, nil
}

// Boot starts a VM on a host and tells only the gateway about it.
func (l *Lab) Boot(host int, vni uint32, ip, name string) (*VM, error) {
	address := netip.PrefixFrom(netip.MustParseAddr(ip), 24)
	vm, err := StartVM(address)
	if err != nil {
		return nil, fmt.Errorf("VM %q: %w", name, err)
	}
	endpoint := Endpoint{vni, address.Addr()}
	l.Gateway.Place(endpoint, l.Hosts[host].address())
	l.Hosts[host].Attach(endpoint, vm.Port)
	return vm, vm.serveAll(name)
}

func (v *VM) serveAll(name string) error {
	services := map[int]func(net.Conn){
		echoPort: func(conn net.Conn) { io.Copy(conn, conn) },
		// The reply confirms that all data arrived.
		sinkPort: func(conn net.Conn) { size, _ := io.Copy(io.Discard, conn); fmt.Fprint(conn, size) },
		namePort: func(conn net.Conn) { io.WriteString(conn, name) },
	}
	for port, service := range services {
		if err := v.serve(port, service); err != nil {
			return err
		}
	}
	return nil
}

func (v *VM) serve(port int, service func(net.Conn)) (err error) {
	var listener net.Listener
	v.Do(func() { listener, err = net.Listen("tcp4", fmt.Sprintf(":%d", port)) })
	if err != nil {
		return err
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() { defer conn.Close(); service(conn) }()
		}
	}()
	return nil
}

func (v *VM) dial(ip string, port int) (conn *net.TCPConn, err error) {
	v.Do(func() {
		var opened net.Conn
		opened, err = net.DialTimeout("tcp4", fmt.Sprintf("%s:%d", ip, port), 1500*time.Millisecond)
		if err == nil {
			conn = opened.(*net.TCPConn)
		}
	})
	return conn, err
}

// AskName returns the name of the VM that answers at an address.
func (v *VM) AskName(ip string) (string, error) {
	conn, err := v.dial(ip, namePort)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	name, err := io.ReadAll(conn)
	return string(name), err
}

// Upload sends data and returns the speed in Mbit/s.
func (v *VM) Upload(ip string, size int64) (float64, error) {
	conn, err := v.dial(ip, sinkPort)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	start := time.Now()
	if _, err := io.CopyN(conn, zeroReader{}, size); err != nil {
		return 0, err
	}
	conn.CloseWrite()
	received, err := io.ReadAll(conn)
	if err != nil || string(received) != fmt.Sprint(size) {
		return 0, fmt.Errorf("receiver got %q bytes, expected %d: %w", received, size, err)
	}
	return float64(size) * 8 / 1e6 / time.Since(start).Seconds(), nil
}

// MedianRTT sends small messages one at a time.
func (v *VM) MedianRTT(ip string, rounds int) (time.Duration, error) {
	conn, err := v.dial(ip, echoPort)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	message, times := make([]byte, 64), make([]time.Duration, rounds)
	for round := range times {
		start := time.Now()
		conn.Write(message)
		if _, err := io.ReadFull(conn, message); err != nil {
			return 0, err
		}
		times[round] = time.Since(start)
	}
	slices.Sort(times)
	return times[rounds/2], nil
}

type zeroReader struct{}

func (zeroReader) Read(buffer []byte) (int, error) { clear(buffer); return len(buffer), nil }
