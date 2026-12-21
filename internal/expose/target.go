// Package expose decides which load balancer ports open on the host.
package expose

import (
	"fmt"
	"time"
)

// ScopeAnnotation selects who can connect. The value is "host" or "lan".
const ScopeAnnotation = "arvid.internal/scope"

const (
	scopeHost = "host"
	scopeLAN  = "lan"
)

// Port is one port of a load balancer.
type Port struct {
	Protocol string
	Number   int32
}

func (p Port) String() string {
	return fmt.Sprintf("%d/%s", p.Number, p.Protocol)
}

// Target is a Service or a Gateway that has a load balancer address.
type Target struct {
	Cluster   string
	Kind      string
	Namespace string
	Name      string
	UID       string
	Address   string
	Scope     string
	Ports     []Port
	Created   time.Time
}

// Key identifies the target in all clusters.
func (t Target) Key() string {
	return t.Cluster + "/" + t.Kind + "/" + t.Namespace + "/" + t.Name
}

// Forwarder is a container that opens the ports of one target.
type Forwarder struct {
	Target      Target
	HostAddress string
}

// Problem tells the user why a target is not open.
type Problem struct {
	Target Target
	Reason string
}
