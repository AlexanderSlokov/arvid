package expose

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// retryDelay prevents a create and delete cycle in each loop when a host
// process uses the port.
const retryDelay = 30 * time.Second

// Snapshot is the state of all clusters at one time.
type Snapshot struct {
	Targets []Target
	// Unreachable contains clusters that exist but did not answer. Their
	// forwarders stay open.
	Unreachable map[string]bool
}

// TargetSource finds load balancers.
type TargetSource interface {
	Targets(ctx context.Context) (Snapshot, error)
}

// ForwarderRunner controls forwarder containers.
type ForwarderRunner interface {
	Running(ctx context.Context) (map[string]RunningForwarder, error)
	Start(ctx context.Context, forwarder Forwarder) error
	Stop(ctx context.Context, running RunningForwarder) error
}

// Reporter shows a message on the Service or the Gateway.
type Reporter interface {
	Report(ctx context.Context, target Target, message string, isProblem bool) error
}

// RunningForwarder is a forwarder container that exists.
type RunningForwarder struct {
	ContainerName string
	Cluster       string
	Fingerprint   string
}

// Reconciler makes the forwarder containers agree with the clusters.
type Reconciler struct {
	Source    TargetSource
	Runner    ForwarderRunner
	Reporter  Reporter
	Addresses HostAddresses
	Now       func() time.Time

	retryAt  map[string]time.Time
	reported map[string]string
}

// Reconcile does one cycle.
//
//	err := reconciler.Reconcile(ctx)
func (r *Reconciler) Reconcile(ctx context.Context) error {
	r.prepareState()
	snapshot, err := r.Source.Targets(ctx)
	if err != nil {
		return fmt.Errorf("find load balancers: %w", err)
	}
	running, err := r.Runner.Running(ctx)
	if err != nil {
		return fmt.Errorf("list forwarders: %w", err)
	}
	forwarders, problems := Plan(snapshot.Targets, r.Addresses)
	r.forgetMissing(snapshot)
	r.reportProblems(ctx, problems)
	if err := r.stopObsolete(ctx, running, forwarders, snapshot.Unreachable); err != nil {
		return err
	}
	r.startMissing(ctx, running, forwarders)
	return nil
}

func (r *Reconciler) reportProblems(ctx context.Context, problems []Problem) {
	for _, problem := range problems {
		r.report(ctx, problem.Target, problem.Reason, true)
	}
}

func (r *Reconciler) prepareState() {
	if r.retryAt != nil {
		return
	}
	r.retryAt = map[string]time.Time{}
	r.reported = map[string]string{}
}

// forgetMissing makes sure that a Service with a used name gets a new message.
func (r *Reconciler) forgetMissing(snapshot Snapshot) {
	present := map[string]bool{}
	for _, target := range snapshot.Targets {
		present[target.Key()] = true
	}
	for key := range r.reported {
		cluster, _, _ := strings.Cut(key, "/")
		if present[key] || snapshot.Unreachable[cluster] {
			continue
		}
		delete(r.reported, key)
		delete(r.retryAt, key)
	}
}

func (r *Reconciler) stopObsolete(ctx context.Context, running map[string]RunningForwarder, wanted []Forwarder, unreachable map[string]bool) error {
	fingerprints := map[string]string{}
	for _, forwarder := range wanted {
		fingerprints[forwarder.Target.Key()] = forwarder.Fingerprint()
	}
	var failures []error
	for key, existing := range running {
		if unreachable[existing.Cluster] || fingerprints[key] == existing.Fingerprint {
			continue
		}
		slog.Info("closing ports", "target", key)
		failures = append(failures, r.Runner.Stop(ctx, existing))
		delete(running, key)
	}
	return errors.Join(failures...)
}

func (r *Reconciler) startMissing(ctx context.Context, running map[string]RunningForwarder, wanted []Forwarder) {
	for _, forwarder := range wanted {
		key := forwarder.Target.Key()
		if _, exists := running[key]; exists {
			r.report(ctx, forwarder.Target, forwarder.openMessage(), false)
			continue
		}
		if r.Now().Before(r.retryAt[key]) {
			continue
		}
		if err := r.Runner.Start(ctx, forwarder); err != nil {
			r.retryAt[key] = r.Now().Add(retryDelay)
			r.report(ctx, forwarder.Target, fmt.Sprintf("cannot open ports on %s: %v", forwarder.HostAddress, err), true)
			continue
		}
		r.report(ctx, forwarder.Target, forwarder.openMessage(), false)
	}
}

// report sends each message one time, not in each cycle.
func (r *Reconciler) report(ctx context.Context, target Target, message string, isProblem bool) {
	if r.reported[target.Key()] == message {
		return
	}
	r.reported[target.Key()] = message
	slog.Info(message, "target", target.Key(), "problem", isProblem)
	if err := r.Reporter.Report(ctx, target, message, isProblem); err != nil {
		slog.Warn("event not written", "target", target.Key(), "error", err)
	}
}
