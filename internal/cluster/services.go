package cluster

import (
	"context"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/AlexanderSlokov/arvid/internal/expose"
)

func listServices(ctx context.Context, client kubernetes.Interface, cluster string) ([]expose.Target, error) {
	services, err := client.CoreV1().Services(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	var targets []expose.Target
	for _, service := range services.Items {
		address := loadBalancerAddress(service)
		if address == "" || service.DeletionTimestamp != nil {
			continue
		}
		target := newTarget(cluster, "Service", &service.ObjectMeta, address)
		target.Ports = servicePorts(service.Spec.Ports)
		targets = append(targets, target)
	}
	return targets, nil
}

func newTarget(cluster, kind string, meta metav1.Object, address string) expose.Target {
	return expose.Target{
		Cluster:   cluster,
		Kind:      kind,
		Namespace: meta.GetNamespace(),
		Name:      meta.GetName(),
		UID:       string(meta.GetUID()),
		Address:   address,
		Scope:     meta.GetAnnotations()[expose.ScopeAnnotation],
		Created:   meta.GetCreationTimestamp().Time,
	}
}

func loadBalancerAddress(service corev1.Service) string {
	if service.Spec.Type != corev1.ServiceTypeLoadBalancer {
		return ""
	}
	for _, ingress := range service.Status.LoadBalancer.Ingress {
		if ingress.IP != "" {
			return ingress.IP
		}
	}
	return ""
}

func servicePorts(servicePorts []corev1.ServicePort) []expose.Port {
	var ports []expose.Port
	for _, port := range servicePorts {
		if port.Protocol == corev1.ProtocolSCTP {
			continue
		}
		protocol := strings.ToLower(string(port.Protocol))
		ports = append(ports, expose.Port{Protocol: protocol, Number: port.Port})
	}
	return ports
}
