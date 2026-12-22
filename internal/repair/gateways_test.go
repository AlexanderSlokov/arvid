package repair

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/AlexanderSlokov/arvid/internal/dockerapi"
)

var controllerStarted = time.Date(2026, 12, 22, 11, 23, 0, 500, time.UTC)

// fakeDocker holds containers by label and records deletions.
type fakeDocker struct {
	byLabel map[string][]dockerapi.Container
	removed []string
}

func (f *fakeDocker) ListContainers(_ context.Context, label string, _ bool) ([]dockerapi.Container, error) {
	return f.byLabel[label], nil
}

func (f *fakeDocker) StartedAt(context.Context, string) (time.Time, error) {
	return controllerStarted, nil
}

func (f *fakeDocker) RemoveContainer(_ context.Context, name string) error {
	f.removed = append(f.removed, name)
	return nil
}

func proxy(name string, created time.Time) dockerapi.Container {
	return dockerapi.Container{Names: []string{"/" + name}, Created: created.Unix()}
}

func runRepair(t *testing.T, docker *fakeDocker) {
	t.Helper()
	if err := (&GatewayProxyRepair{Docker: docker, ControllerLabel: ControllerLabel}).Repair(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestRepairDeletesOnlyProxiesOlderThanController(t *testing.T) {
	docker := &fakeDocker{byLabel: map[string][]dockerapi.Container{
		ControllerLabel: {{ID: "controller"}},
		gatewayProxyLabel: {
			proxy("kindccm-gw-old", controllerStarted.Add(-time.Hour)),
			proxy("kindccm-gw-same-second", controllerStarted),
			proxy("kindccm-gw-new", controllerStarted.Add(time.Minute)),
		},
	}}
	runRepair(t, docker)
	if !slices.Equal(docker.removed, []string{"kindccm-gw-old"}) {
		t.Fatalf("got deletions %v, expected only kindccm-gw-old", docker.removed)
	}
}

func TestRepairDoesNothingWithoutController(t *testing.T) {
	docker := &fakeDocker{byLabel: map[string][]dockerapi.Container{
		gatewayProxyLabel: {proxy("kindccm-gw-old", controllerStarted.Add(-time.Hour))},
	}}
	runRepair(t, docker)
	if len(docker.removed) != 0 {
		t.Fatalf("got deletions %v, expected none when cloud-provider-kind does not run", docker.removed)
	}
}
