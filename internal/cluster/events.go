package cluster

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/AlexanderSlokov/arvid/internal/expose"
)

// Report writes a Kubernetes Event, which "kubectl describe" shows.
func (r *Registry) Report(ctx context.Context, target expose.Target, message string, isProblem bool) error {
	connected, ok := r.connections[target.Cluster]
	if !ok {
		return fmt.Errorf("no connection to cluster %q, expected a cluster that Arvid read before", target.Cluster)
	}
	event := newEvent(target, message, isProblem, metav1.NewTime(time.Now()))
	_, err := connected.kubernetes.CoreV1().Events(target.Namespace).Create(ctx, event, metav1.CreateOptions{})
	return err
}

func newEvent(target expose.Target, message string, isProblem bool, now metav1.Time) *corev1.Event {
	eventType, reason, apiVersion := corev1.EventTypeNormal, "PortsOpen", "v1"
	if isProblem {
		eventType, reason = corev1.EventTypeWarning, "PortsNotOpen"
	}
	if target.Kind == "Gateway" {
		apiVersion = gatewayResource.GroupVersion().String()
	}
	return &corev1.Event{
		ObjectMeta: metav1.ObjectMeta{GenerateName: target.Name + ".arvid-", Namespace: target.Namespace},
		InvolvedObject: corev1.ObjectReference{
			APIVersion: apiVersion, Kind: target.Kind, Namespace: target.Namespace,
			Name: target.Name, UID: types.UID(target.UID),
		},
		Type: eventType, Reason: reason, Message: message, Count: 1,
		FirstTimestamp: now, LastTimestamp: now, Source: corev1.EventSource{Component: "arvid"},
	}
}
