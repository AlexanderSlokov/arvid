// Package cluster reads load balancers from all Kind clusters on the Docker host.
package cluster

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/AlexanderSlokov/arvid/internal/dockerapi"
	"github.com/AlexanderSlokov/arvid/internal/expose"
)

const (
	controlPlaneLabel = "io.x-k8s.kind.role=control-plane"
	clusterNameLabel  = "io.x-k8s.kind.cluster"
	adminConfigPath   = "/etc/kubernetes/admin.conf"
	requestTimeout    = 5 * time.Second
)

// NodeReader reads Kind nodes from Docker.
type NodeReader interface {
	ListContainers(ctx context.Context, label string, includeStopped bool) ([]dockerapi.Container, error)
	ReadFile(ctx context.Context, container, path string) ([]byte, error)
}

type connection struct {
	nodeID     string
	kubernetes kubernetes.Interface
	dynamic    dynamic.Interface
}

// Registry keeps one connection for each Kind cluster.
type Registry struct {
	docker      NodeReader
	connections map[string]connection
}

// NewRegistry makes a registry with no connections.
//
//	registry := cluster.NewRegistry(docker)
func NewRegistry(docker NodeReader) *Registry {
	return &Registry{docker: docker, connections: map[string]connection{}}
}

// Targets returns the load balancers of all clusters.
func (r *Registry) Targets(ctx context.Context) (expose.Snapshot, error) {
	nodes, err := r.docker.ListContainers(ctx, controlPlaneLabel, false)
	if err != nil {
		return expose.Snapshot{}, err
	}
	snapshot := expose.Snapshot{Unreachable: map[string]bool{}}
	for name, node := range firstNodePerCluster(nodes) {
		targets, err := r.clusterTargets(ctx, name, node)
		if err != nil {
			slog.Warn("cluster did not answer", "cluster", name, "error", err)
			snapshot.Unreachable[name] = true
			continue
		}
		snapshot.Targets = append(snapshot.Targets, targets...)
	}
	return snapshot, nil
}

func firstNodePerCluster(nodes []dockerapi.Container) map[string]dockerapi.Container {
	first := map[string]dockerapi.Container{}
	for _, node := range nodes {
		name := node.Labels[clusterNameLabel]
		if current, exists := first[name]; !exists || node.Name() < current.Name() {
			first[name] = node
		}
	}
	return first
}

func (r *Registry) clusterTargets(ctx context.Context, name string, node dockerapi.Container) ([]expose.Target, error) {
	connected, err := r.connect(ctx, name, node)
	if err != nil {
		return nil, err
	}
	services, err := listServices(ctx, connected.kubernetes, name)
	if err != nil {
		return nil, err
	}
	gateways, err := listGateways(ctx, connected.dynamic, name)
	return append(services, gateways...), err
}

// connect uses the node ID to find a cluster that was deleted and made again
// with the same name. Such a cluster has new certificates.
func (r *Registry) connect(ctx context.Context, name string, node dockerapi.Container) (connection, error) {
	if known, ok := r.connections[name]; ok && known.nodeID == node.ID {
		return known, nil
	}
	adminConfig, err := r.docker.ReadFile(ctx, node.ID, adminConfigPath)
	if err != nil {
		return connection{}, err
	}
	config, err := nodeConfig(adminConfig, node.Name())
	if err != nil {
		return connection{}, fmt.Errorf("cluster %q: %w", name, err)
	}
	created, err := newConnection(node.ID, config)
	if err == nil {
		r.connections[name] = created
	}
	return created, err
}

// nodeConfig uses the container name of the node, because the exposer is on the
// same Docker network.
func nodeConfig(adminConfig []byte, nodeName string) (*rest.Config, error) {
	config, err := clientcmd.RESTConfigFromKubeConfig(adminConfig)
	if err != nil {
		return nil, fmt.Errorf("invalid %s, expected a kubeconfig: %w", adminConfigPath, err)
	}
	config.Host = "https://" + nodeName + ":6443"
	config.Timeout = requestTimeout
	return config, nil
}

func newConnection(nodeID string, config *rest.Config) (connection, error) {
	typed, err := kubernetes.NewForConfig(config)
	if err != nil {
		return connection{}, err
	}
	untyped, err := dynamic.NewForConfig(config)
	return connection{nodeID: nodeID, kubernetes: typed, dynamic: untyped}, err
}
