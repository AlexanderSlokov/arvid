package forward

import (
	"context"
	"log/slog"
	"net"
	"sync"
	"time"
)

const (
	udpIdleTimeout  = 60 * time.Second
	maxDatagramSize = 65535
)

// udpRelay keeps one upstream socket for each client, so that replies go back
// to the correct client.
type udpRelay struct {
	listener net.PacketConn
	upstream string
	mutex    sync.Mutex
	sessions map[string]net.Conn
}

// ServeUDP forwards datagrams until the context ends.
//
//	err := forward.ServeUDP(ctx, packetConn, "172.18.0.6:5353")
func ServeUDP(ctx context.Context, listener net.PacketConn, upstream string) error {
	stop := context.AfterFunc(ctx, func() { listener.Close() })
	defer stop()
	relay := &udpRelay{listener: listener, upstream: upstream, sessions: map[string]net.Conn{}}
	buffer := make([]byte, maxDatagramSize)
	for {
		size, client, err := listener.ReadFrom(buffer)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		relay.sendUpstream(client, buffer[:size])
	}
}

func (r *udpRelay) sendUpstream(client net.Addr, datagram []byte) {
	session, err := r.sessionFor(client)
	if err == nil {
		_ = session.SetReadDeadline(time.Now().Add(udpIdleTimeout))
		_, err = session.Write(datagram)
	}
	if err != nil {
		slog.Warn("datagram not sent", "upstream", r.upstream, "error", err)
	}
}

func (r *udpRelay) sessionFor(client net.Addr) (net.Conn, error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if session, ok := r.sessions[client.String()]; ok {
		return session, nil
	}
	session, err := net.Dial("udp", r.upstream)
	if err != nil {
		return nil, err
	}
	r.sessions[client.String()] = session
	go r.returnReplies(client, session)
	return session, nil
}

func (r *udpRelay) returnReplies(client net.Addr, session net.Conn) {
	defer r.endSession(client, session)
	buffer := make([]byte, maxDatagramSize)
	for {
		size, err := session.Read(buffer)
		if err != nil {
			return
		}
		_ = session.SetReadDeadline(time.Now().Add(udpIdleTimeout))
		_, _ = r.listener.WriteTo(buffer[:size], client)
	}
}

func (r *udpRelay) endSession(client net.Addr, session net.Conn) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	delete(r.sessions, client.String())
	session.Close()
}
