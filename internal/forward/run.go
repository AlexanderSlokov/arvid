package forward

import (
	"context"
	"fmt"
	"net"
)

// Run serves all mappings. It returns when the context ends or one mapping fails.
//
//	err := forward.Run(ctx, []forward.Mapping{{Protocol: "tcp", Port: "80", Upstream: "172.18.0.5:80"}})
func Run(ctx context.Context, mappings []Mapping) error {
	if len(mappings) == 0 {
		return fmt.Errorf("no mappings, expected one or more of tcp|udp/<port>=<ip>:<port>")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan error, len(mappings))
	for _, mapping := range mappings {
		go func() { results <- serve(ctx, mapping) }()
	}
	return <-results
}

func serve(ctx context.Context, mapping Mapping) error {
	if mapping.Protocol == "udp" {
		listener, err := net.ListenPacket("udp", ":"+mapping.Port)
		if err != nil {
			return err
		}
		return ServeUDP(ctx, listener, mapping.Upstream)
	}
	listener, err := net.Listen("tcp", ":"+mapping.Port)
	if err != nil {
		return err
	}
	return ServeTCP(ctx, listener, mapping.Upstream)
}
