// Package guard stands between cloud-provider-kind and Docker.
//
// cloud-provider-kind 0.12.0 publishes each load balancer, and the Envoy admin
// port, on 0.0.0.0. Docker Desktop then opens them to the LAN. The guard moves
// these ports to a loopback address, so that only Arvid decides what is open.
package guard

import (
	"encoding/json"
	"fmt"

	"github.com/AlexanderSlokov/arvid/internal/dockerapi"
)

type rawObject map[string]json.RawMessage

// RestrictPorts changes a container create request. Each published port uses
// hostAddress, and Docker publishes no other ports. Other fields do not change.
//
//	body, err := guard.RestrictPorts(body, "127.0.0.1")
func RestrictPorts(body []byte, hostAddress string) ([]byte, error) {
	var request, hostConfig rawObject
	if err := json.Unmarshal(body, &request); err != nil {
		return nil, fmt.Errorf("invalid create request, expected a JSON object: %w", err)
	}
	if raw := request["HostConfig"]; len(raw) == 0 || string(raw) == "null" {
		return body, nil
	}
	if err := json.Unmarshal(request["HostConfig"], &hostConfig); err != nil {
		return nil, fmt.Errorf("invalid HostConfig, expected a JSON object: %w", err)
	}
	if err := restrictHostConfig(hostConfig, hostAddress); err != nil {
		return nil, err
	}
	var err error
	if request["HostConfig"], err = json.Marshal(hostConfig); err != nil {
		return nil, err
	}
	return json.Marshal(request)
}

func restrictHostConfig(hostConfig rawObject, hostAddress string) error {
	bindings := map[string][]dockerapi.PortBinding{}
	if raw := hostConfig["PortBindings"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &bindings); err != nil {
			return fmt.Errorf("invalid PortBindings %s, expected a map of port lists: %w", raw, err)
		}
	}
	for _, published := range bindings {
		for index := range published {
			published[index].HostIP = hostAddress
		}
	}
	encoded, err := json.Marshal(bindings)
	hostConfig["PortBindings"] = encoded
	hostConfig["PublishAllPorts"] = json.RawMessage("false")
	return err
}
