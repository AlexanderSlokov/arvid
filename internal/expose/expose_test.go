package expose

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

var start = time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)

func service(name string, port int32, age int) Target {
	return Target{
		Cluster: "dev", Kind: "Service", Namespace: "default", Name: name, Address: "172.18.0." + name,
		Ports: []Port{{Protocol: "tcp", Number: port}}, Created: start.Add(time.Duration(age) * time.Second),
	}
}

func withScope(target Target, scope string) Target {
	target.Scope = scope
	return target
}

func TestPlanOldestTargetKeepsPort(t *testing.T) {
	forwarders, problems := Plan([]Target{service("2", 80, 2), service("1", 80, 1)}, HostAddresses{Host: "127.0.0.1"})
	if len(forwarders) != 1 || forwarders[0].Target.Name != "1" {
		t.Fatalf("got %v, expected only target 1", forwarders)
	}
	if len(problems) != 1 || !strings.Contains(problems[0].Reason, "dev/Service/default/1") {
		t.Fatalf("got %v, expected a problem that names the owner", problems)
	}
}

func TestPlanScopes(t *testing.T) {
	addresses := HostAddresses{Host: "127.0.0.1", LAN: "192.168.1.10"}
	targets := []Target{service("1", 80, 1), withScope(service("2", 80, 2), "lan"), withScope(service("3", 81, 3), "wan")}
	forwarders, problems := Plan(targets, addresses)
	if len(forwarders) != 2 || forwarders[0].HostAddress != "127.0.0.1" || forwarders[1].HostAddress != "192.168.1.10" {
		t.Fatalf("got %v, expected one host and one LAN forwarder", forwarders)
	}
	if len(problems) != 1 || problems[0].Target.Name != "3" {
		t.Fatalf("got %v, expected a problem for the invalid scope", problems)
	}
}

func TestPlanLANScopeNeedsAddress(t *testing.T) {
	forwarders, problems := Plan([]Target{withScope(service("1", 80, 1), "lan")}, HostAddresses{Host: "127.0.0.1"})
	if len(forwarders) != 0 || len(problems) != 1 {
		t.Fatalf("got %v and %v, expected one problem and no open port", forwarders, problems)
	}
}

func TestPlanIgnoresGatewayWithServiceAddress(t *testing.T) {
	gateway := service("1", 80, 0)
	gateway.Kind = "Gateway"
	forwarders, problems := Plan([]Target{gateway, service("1", 80, 5)}, HostAddresses{Host: "127.0.0.1"})
	if len(forwarders) != 1 || forwarders[0].Target.Kind != "Service" || len(problems) != 0 {
		t.Fatalf("got %v and %v, expected only the Service", forwarders, problems)
	}
}

func TestContainerSpecUsesOnlySelectedAddress(t *testing.T) {
	forwarder := Forwarder{Target: service("5", 80, 0), HostAddress: "127.0.0.1"}
	spec := forwarder.containerSpec("arvid:dev")
	if got := spec.HostConfig.PortBindings["80/tcp"][0]; got.HostIP != "127.0.0.1" || got.HostPort != "80" {
		t.Errorf("got binding %v, expected 127.0.0.1:80", got)
	}
	if spec.Cmd[1] != "tcp/80=172.18.0.5:80" {
		t.Errorf("got command %v, expected mapping tcp/80=172.18.0.5:80", spec.Cmd)
	}
}

type fakeSource struct{ snapshot Snapshot }

func (f *fakeSource) Targets(context.Context) (Snapshot, error) { return f.snapshot, nil }

type fakeRunner struct {
	running  map[string]RunningForwarder
	attempts int
	failure  error
}

func (f *fakeRunner) Running(context.Context) (map[string]RunningForwarder, error) {
	copied := map[string]RunningForwarder{}
	for key, value := range f.running {
		copied[key] = value
	}
	return copied, nil
}

func (f *fakeRunner) Start(_ context.Context, forwarder Forwarder) error {
	f.attempts++
	if f.failure != nil {
		return f.failure
	}
	key := forwarder.Target.Key()
	f.running[key] = RunningForwarder{ContainerName: key, Cluster: forwarder.Target.Cluster, Fingerprint: forwarder.Fingerprint()}
	return nil
}

func (f *fakeRunner) Stop(_ context.Context, running RunningForwarder) error {
	delete(f.running, running.ContainerName)
	return nil
}

type fakeReporter struct{ messages []string }

func (f *fakeReporter) Report(_ context.Context, _ Target, message string, _ bool) error {
	f.messages = append(f.messages, message)
	return nil
}

type fixture struct {
	source     *fakeSource
	runner     *fakeRunner
	reporter   *fakeReporter
	reconciler *Reconciler
	now        time.Time
}

func newFixture(targets ...Target) *fixture {
	f := &fixture{
		source: &fakeSource{Snapshot{Targets: targets}}, runner: &fakeRunner{running: map[string]RunningForwarder{}},
		reporter: &fakeReporter{}, now: start,
	}
	f.reconciler = &Reconciler{
		Source: f.source, Runner: f.runner, Reporter: f.reporter,
		Addresses: HostAddresses{Host: "127.0.0.1"}, Now: func() time.Time { return f.now },
	}
	return f
}

func (f *fixture) cycle(t *testing.T) {
	t.Helper()
	if err := f.reconciler.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestReconcileOpensOneTimeAndCloses(t *testing.T) {
	f := newFixture(service("1", 80, 0))
	f.cycle(t)
	f.cycle(t)
	if f.runner.attempts != 1 || len(f.reporter.messages) != 1 {
		t.Fatalf("got %d starts and messages %v, expected one of each", f.runner.attempts, f.reporter.messages)
	}
	f.source.snapshot = Snapshot{}
	f.cycle(t)
	if len(f.runner.running) != 0 {
		t.Fatalf("got %v, expected no forwarder after deletion", f.runner.running)
	}
}

func TestReconcileReplacesForwarderWhenPortChanges(t *testing.T) {
	f := newFixture(service("1", 80, 0))
	f.cycle(t)
	f.source.snapshot.Targets[0].Ports[0].Number = 81
	f.cycle(t)
	if f.runner.attempts != 2 || len(f.runner.running) != 1 {
		t.Fatalf("got %d starts and %v, expected a new forwarder", f.runner.attempts, f.runner.running)
	}
}

func TestReconcileKeepsForwarderWhenClusterDoesNotAnswer(t *testing.T) {
	f := newFixture(service("1", 80, 0))
	f.cycle(t)
	f.source.snapshot = Snapshot{Unreachable: map[string]bool{"dev": true}}
	f.cycle(t)
	if len(f.runner.running) != 1 {
		t.Fatal("got no forwarder, expected the forwarder to stay open")
	}
}

func TestReconcileWaitsBeforeItTriesAgain(t *testing.T) {
	f := newFixture(service("1", 80, 0))
	f.runner.failure = errors.New("port is in use")
	f.cycle(t)
	f.cycle(t)
	if f.runner.attempts != 1 || len(f.reporter.messages) != 1 {
		t.Fatalf("got %d starts and messages %v, expected one of each", f.runner.attempts, f.reporter.messages)
	}
	f.now = f.now.Add(retryDelay)
	f.runner.failure = nil
	f.cycle(t)
	if len(f.runner.running) != 1 {
		t.Fatal("got no forwarder, expected a start after the delay")
	}
}
