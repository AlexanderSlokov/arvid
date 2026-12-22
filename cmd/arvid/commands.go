package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/AlexanderSlokov/arvid/internal/cluster"
	"github.com/AlexanderSlokov/arvid/internal/dockerapi"
	"github.com/AlexanderSlokov/arvid/internal/expose"
	"github.com/AlexanderSlokov/arvid/internal/forward"
	"github.com/AlexanderSlokov/arvid/internal/guard"
	"github.com/AlexanderSlokov/arvid/internal/repair"
)

const (
	dockerSocket  = "/var/run/docker.sock"
	guardSocket   = "/run/arvid/docker.sock"
	loopback      = "127.0.0.1"
	cycleInterval = 2 * time.Second
	cycleTimeout  = 60 * time.Second
)

type environment func(name string) string

func runExpose(ctx context.Context, env environment) error {
	addresses, err := readAddresses(env)
	if err != nil {
		return err
	}
	docker := dockerapi.New(dockerSocket)
	registry := cluster.NewRegistry(docker)
	reconciler := &expose.Reconciler{
		Source:    registry,
		Runner:    &expose.ContainerRunner{Docker: docker, Image: cmp.Or(env("ARVID_IMAGE"), "arvid:dev")},
		Reporter:  registry,
		Addresses: addresses,
		Now:       time.Now,
	}
	slog.Info("Arvid monitors Kind clusters", "host_address", addresses.Host, "lan_address", addresses.LAN)
	gatewayRepair := &repair.GatewayProxyRepair{Docker: docker, ControllerLabel: repair.ControllerLabel}
	return repeatCycles(ctx, reconciler.Reconcile, gatewayRepair.Repair)
}

func readAddresses(env environment) (expose.HostAddresses, error) {
	addresses := expose.HostAddresses{Host: loopback, LAN: env("ARVID_LAN_ADDRESS")}
	parsed := net.ParseIP(addresses.LAN)
	if addresses.LAN == "" || (parsed != nil && !parsed.IsUnspecified() && !parsed.IsLoopback()) {
		return addresses, nil
	}
	return addresses, fmt.Errorf("invalid ARVID_LAN_ADDRESS %q, expected one IP address of the host, such as 192.168.1.10", addresses.LAN)
}

// cycleStep is one task that runs in each cycle.
type cycleStep func(ctx context.Context) error

func repeatCycles(ctx context.Context, steps ...cycleStep) error {
	ticker := time.NewTicker(cycleInterval)
	defer ticker.Stop()
	for {
		runSteps(ctx, steps)
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func runGuard(ctx context.Context, _ environment) error {
	if err := os.Remove(guardSocket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	listener, err := net.Listen("unix", guardSocket)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: guard.NewProxy(dockerapi.SocketTransport(dockerSocket), loopback)}
	context.AfterFunc(ctx, func() { server.Close() })
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func runForward(ctx context.Context, arguments []string) error {
	mappings := make([]forward.Mapping, 0, len(arguments))
	for _, argument := range arguments {
		mapping, err := forward.ParseMapping(argument)
		if err != nil {
			return err
		}
		mappings = append(mappings, mapping)
	}
	return forward.Run(ctx, mappings)
}

// runSteps runs each step with its own timeout, so that a slow step does not
// stop the other steps.
func runSteps(ctx context.Context, steps []cycleStep) {
	for _, step := range steps {
		cycle, cancel := context.WithTimeout(ctx, cycleTimeout)
		if err := step(cycle); err != nil && ctx.Err() == nil {
			slog.Error("cycle step failed", "error", err)
		}
		cancel()
	}
}
