package forward

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"sync"
	"time"
)

const dialTimeout = 5 * time.Second

// ServeTCP forwards each connection until the context ends.
//
//	err := forward.ServeTCP(ctx, listener, "172.18.0.5:80")
func ServeTCP(ctx context.Context, listener net.Listener, upstream string) error {
	stop := context.AfterFunc(ctx, func() { listener.Close() })
	defer stop()
	for {
		client, err := listener.Accept()
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(err, net.ErrClosed) {
			return err
		}
		if err != nil {
			slog.Warn("accept failed", "error", err)
			time.Sleep(50 * time.Millisecond)
			continue
		}
		go joinTCP(client, upstream)
	}
}

func joinTCP(client net.Conn, upstream string) {
	defer client.Close()
	server, err := net.DialTimeout("tcp", upstream, dialTimeout)
	if err != nil {
		slog.Warn("upstream is not available", "upstream", upstream, "error", err)
		return
	}
	defer server.Close()
	var copies sync.WaitGroup
	copies.Go(func() { copyThenCloseWrite(server, client) })
	copies.Go(func() { copyThenCloseWrite(client, server) })
	copies.Wait()
}

// copyThenCloseWrite closes only the write side. Some protocols send a full
// request, close their side, and then wait for the reply.
func copyThenCloseWrite(destination, source net.Conn) {
	_, _ = io.Copy(destination, source)
	if half, ok := destination.(interface{ CloseWrite() error }); ok {
		_ = half.CloseWrite()
	}
}
