package expose

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"strings"

	"github.com/AlexanderSlokov/arvid/internal/dockerapi"
	"github.com/AlexanderSlokov/arvid/internal/forward"
)

const (
	labelTarget      = "arvid.internal/target"
	labelCluster     = "arvid.internal/cluster"
	labelFingerprint = "arvid.internal/fingerprint"
	kindNetwork      = "kind"
)

// ContainerRunner runs each forwarder as a Docker container.
type ContainerRunner struct {
	Docker *dockerapi.Client
	Image  string
}

func (f Forwarder) mappings() []forward.Mapping {
	mappings := make([]forward.Mapping, 0, len(f.Target.Ports))
	for _, port := range f.Target.Ports {
		number := fmt.Sprint(port.Number)
		upstream := net.JoinHostPort(f.Target.Address, number)
		mappings = append(mappings, forward.Mapping{Protocol: port.Protocol, Port: number, Upstream: upstream})
	}
	return mappings
}

// Fingerprint changes when the container must be made again.
func (f Forwarder) Fingerprint() string {
	sum := sha256.Sum256([]byte(f.HostAddress + fmt.Sprint(f.mappings())))
	return hex.EncodeToString(sum[:8])
}

func (f Forwarder) openMessage() string {
	open := make([]string, 0, len(f.Target.Ports))
	for _, port := range f.Target.Ports {
		open = append(open, net.JoinHostPort(f.HostAddress, fmt.Sprint(port.Number))+"/"+port.Protocol)
	}
	return "open on the host: " + strings.Join(open, ", ")
}

func (f Forwarder) containerName() string {
	return "arvid-" + strings.ToLower(strings.ReplaceAll(f.Target.Key(), "/", "-"))
}

func (f Forwarder) containerSpec(image string) dockerapi.ContainerSpec {
	spec := dockerapi.ContainerSpec{
		Image:        image,
		Cmd:          []string{"forward"},
		Labels:       map[string]string{labelTarget: f.Target.Key(), labelCluster: f.Target.Cluster, labelFingerprint: f.Fingerprint()},
		ExposedPorts: map[string]struct{}{},
		HostConfig: dockerapi.HostConfig{
			NetworkMode:   kindNetwork,
			PortBindings:  map[string][]dockerapi.PortBinding{},
			RestartPolicy: dockerapi.RestartPolicy{Name: "unless-stopped"},
		},
	}
	for _, mapping := range f.mappings() {
		port := mapping.Port + "/" + mapping.Protocol
		spec.Cmd = append(spec.Cmd, mapping.String())
		spec.ExposedPorts[port] = struct{}{}
		spec.HostConfig.PortBindings[port] = []dockerapi.PortBinding{{HostIP: f.HostAddress, HostPort: mapping.Port}}
	}
	return spec
}

// Running returns the forwarder containers by target key. A container that does
// not run has an empty fingerprint, so that Arvid makes it again.
func (r *ContainerRunner) Running(ctx context.Context) (map[string]RunningForwarder, error) {
	containers, err := r.Docker.ListContainers(ctx, labelTarget, true)
	if err != nil {
		return nil, err
	}
	running := map[string]RunningForwarder{}
	for _, container := range containers {
		existing := RunningForwarder{ContainerName: container.Name(), Cluster: container.Labels[labelCluster]}
		if container.State == "running" || container.State == "restarting" {
			existing.Fingerprint = container.Labels[labelFingerprint]
		}
		running[container.Labels[labelTarget]] = existing
	}
	return running, nil
}

// Start opens the ports of a forwarder.
func (r *ContainerRunner) Start(ctx context.Context, forwarder Forwarder) error {
	return r.Docker.RunContainer(ctx, forwarder.containerName(), forwarder.containerSpec(r.Image))
}

// Stop closes the ports of a forwarder.
func (r *ContainerRunner) Stop(ctx context.Context, running RunningForwarder) error {
	return r.Docker.RemoveContainer(ctx, running.ContainerName)
}
