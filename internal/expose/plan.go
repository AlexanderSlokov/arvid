package expose

import (
	"cmp"
	"fmt"
	"slices"
)

// HostAddresses contains the host address for each scope.
type HostAddresses struct {
	Host string
	LAN  string
}

// Plan selects the forwarders for the targets. The oldest target keeps a port
// when two targets want it, so that a new Service cannot take a URL in use.
//
//	forwarders, problems := expose.Plan(targets, expose.HostAddresses{Host: "127.0.0.1"})
func Plan(targets []Target, addresses HostAddresses) ([]Forwarder, []Problem) {
	var forwarders []Forwarder
	var problems []Problem
	owners := map[string]string{}
	for _, target := range removeDuplicateGateways(oldestFirst(targets)) {
		address, err := addresses.forScope(target.Scope)
		if err == nil {
			err = claimPorts(owners, target, address)
		}
		if err != nil {
			problems = append(problems, Problem{Target: target, Reason: err.Error()})
			continue
		}
		forwarders = append(forwarders, Forwarder{Target: target, HostAddress: address})
	}
	return forwarders, problems
}

func oldestFirst(targets []Target) []Target {
	return slices.SortedFunc(slices.Values(targets), func(a, b Target) int {
		return cmp.Or(a.Created.Compare(b.Created), cmp.Compare(a.Key(), b.Key()))
	})
}

// removeDuplicateGateways drops a Gateway when a Service has the same address.
// Controllers such as Envoy Gateway make a Service for each Gateway.
func removeDuplicateGateways(targets []Target) []Target {
	serviceAddresses := map[string]bool{}
	for _, target := range targets {
		if target.Kind == "Service" {
			serviceAddresses[target.Cluster+"/"+target.Address] = true
		}
	}
	return slices.DeleteFunc(targets, func(target Target) bool {
		return target.Kind == "Gateway" && serviceAddresses[target.Cluster+"/"+target.Address]
	})
}

func (a HostAddresses) forScope(scope string) (string, error) {
	switch scope {
	case "", scopeHost:
		return a.Host, nil
	case scopeLAN:
		if a.LAN == "" {
			return "", fmt.Errorf("scope %q needs the LAN address of the host. Set ARVID_LAN_ADDRESS in .env and start Arvid again", scope)
		}
		return a.LAN, nil
	}
	return "", fmt.Errorf("invalid scope %q in annotation %s, expected %q or %q", scope, ScopeAnnotation, scopeHost, scopeLAN)
}

func claimPorts(owners map[string]string, target Target, address string) error {
	for _, port := range target.Ports {
		if owner, used := owners[address+"/"+port.String()]; used {
			return fmt.Errorf("port %s on %s is already in use by %s. Use a different port, or put both applications behind one Gateway", port, address, owner)
		}
	}
	for _, port := range target.Ports {
		owners[address+"/"+port.String()] = target.Key()
	}
	return nil
}
