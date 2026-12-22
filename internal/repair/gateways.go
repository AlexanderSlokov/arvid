// Package repair corrects problems in the containers of cloud-provider-kind.
package repair

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/AlexanderSlokov/arvid/internal/dockerapi"
)

const (
	// ControllerLabel finds the cloud-provider-kind container of the Compose project.
	ControllerLabel = "com.docker.compose.service=cloud-provider-kind"
	// gatewayProxyLabel is on each Envoy container that cloud-provider-kind makes for a Gateway.
	gatewayProxyLabel = "io.x-k8s.cloud-provider-kind.gateway.name"
)

// ContainerControl contains the Docker calls that the repair needs.
type ContainerControl interface {
	ListContainers(ctx context.Context, label string, includeStopped bool) ([]dockerapi.Container, error)
	StartedAt(ctx context.Context, container string) (time.Time, error)
	RemoveContainer(ctx context.Context, name string) error
}

// GatewayProxyRepair deletes Gateway proxies that are older than cloud-provider-kind.
//
// cloud-provider-kind writes its xDS address into the start command of each
// Gateway proxy. When it starts again, its address and port change, and old
// proxies cannot get configuration (kubernetes-sigs/cloud-provider-kind#309).
// cloud-provider-kind makes a deleted proxy again with the new address.
type GatewayProxyRepair struct {
	Docker          ContainerControl
	ControllerLabel string
}

// Repair does one check.
//
//	err := (&repair.GatewayProxyRepair{Docker: docker, ControllerLabel: repair.ControllerLabel}).Repair(ctx)
func (r *GatewayProxyRepair) Repair(ctx context.Context) error {
	controllerStart, found, err := r.controllerStart(ctx)
	if err != nil || !found {
		return err
	}
	proxies, err := r.Docker.ListContainers(ctx, gatewayProxyLabel, true)
	if err != nil {
		return err
	}
	var failures []error
	for _, proxy := range proxies {
		if proxy.Created >= controllerStart.Unix() {
			continue
		}
		slog.Info("deleting Gateway proxy that is older than cloud-provider-kind", "container", proxy.Name())
		failures = append(failures, r.Docker.RemoveContainer(ctx, proxy.Name()))
	}
	return errors.Join(failures...)
}

// controllerStart returns false when cloud-provider-kind does not run, because
// then no proxy can get configuration and a new proxy would also fail.
func (r *GatewayProxyRepair) controllerStart(ctx context.Context) (time.Time, bool, error) {
	controllers, err := r.Docker.ListContainers(ctx, r.ControllerLabel, false)
	if err != nil || len(controllers) == 0 {
		return time.Time{}, false, err
	}
	var latest time.Time
	for _, controller := range controllers {
		started, err := r.Docker.StartedAt(ctx, controller.ID)
		if err != nil {
			return time.Time{}, false, err
		}
		if started.After(latest) {
			latest = started
		}
	}
	return latest, true, nil
}
