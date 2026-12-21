// Package forward copies TCP and UDP traffic from a container port to a load balancer.
package forward

import (
	"fmt"
	"net"
	"strings"
)

// Mapping connects one listen port to one upstream address.
type Mapping struct {
	Protocol string
	Port     string
	Upstream string
}

// String returns the command-line form, which ParseMapping reads.
func (m Mapping) String() string {
	return m.Protocol + "/" + m.Port + "=" + m.Upstream
}

// ParseMapping reads a mapping from the command line.
//
//	mapping, err := forward.ParseMapping("tcp/80=172.18.0.5:80")
func ParseMapping(text string) (Mapping, error) {
	invalid := fmt.Errorf("invalid mapping %q, expected tcp|udp/<port>=<ip>:<port>", text)
	listen, upstream, found := strings.Cut(text, "=")
	protocol, port, hasPort := strings.Cut(listen, "/")
	if !found || !hasPort || (protocol != "tcp" && protocol != "udp") {
		return Mapping{}, invalid
	}
	if _, _, err := net.SplitHostPort(upstream); err != nil {
		return Mapping{}, invalid
	}
	return Mapping{Protocol: protocol, Port: port, Upstream: upstream}, nil
}
