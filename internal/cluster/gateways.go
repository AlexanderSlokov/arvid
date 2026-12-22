package cluster

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

	"github.com/AlexanderSlokov/arvid/internal/expose"
)

var gatewayResource = schema.GroupVersionResource{Group: "gateway.networking.k8s.io", Version: "v1", Resource: "gateways"}

// gatewayFields contains only the fields that Arvid reads.
type gatewayFields struct {
	Spec struct {
		Listeners []struct {
			Port     int32  `json:"port"`
			Protocol string `json:"protocol"`
		} `json:"listeners"`
	} `json:"spec"`
	Status struct {
		Addresses []struct {
			Type  string `json:"type"`
			Value string `json:"value"`
		} `json:"addresses"`
	} `json:"status"`
}

func listGateways(ctx context.Context, client dynamic.Interface, cluster string) ([]expose.Target, error) {
	gateways, err := client.Resource(gatewayResource).List(ctx, metav1.ListOptions{})
	if apierrors.IsNotFound(err) {
		return nil, nil // The cluster does not have the Gateway API.
	}
	if err != nil {
		return nil, err
	}
	var targets []expose.Target
	for _, gateway := range gateways.Items {
		target, err := gatewayTarget(cluster, gateway)
		if err != nil {
			return nil, err
		}
		if target.Address != "" && gateway.GetDeletionTimestamp() == nil {
			targets = append(targets, target)
		}
	}
	return targets, nil
}

func gatewayTarget(cluster string, gateway unstructured.Unstructured) (expose.Target, error) {
	fields, err := readGateway(gateway)
	target := newTarget(cluster, "Gateway", &gateway, fields.address())
	target.Ports = fields.ports()
	return target, err
}

func readGateway(gateway unstructured.Unstructured) (gatewayFields, error) {
	var fields gatewayFields
	raw, err := gateway.MarshalJSON()
	if err == nil {
		err = json.Unmarshal(raw, &fields)
	}
	if err != nil {
		return fields, fmt.Errorf("invalid Gateway %s/%s, expected version v1: %w", gateway.GetNamespace(), gateway.GetName(), err)
	}
	return fields, nil
}

func (g gatewayFields) address() string {
	for _, address := range g.Status.Addresses {
		if address.Type == "" || address.Type == "IPAddress" {
			return address.Value
		}
	}
	return ""
}

// ports removes duplicates, because listeners with different host names can use one port.
func (g gatewayFields) ports() []expose.Port {
	var ports []expose.Port
	for _, listener := range g.Spec.Listeners {
		port := expose.Port{Protocol: "tcp", Number: listener.Port}
		if listener.Protocol == "UDP" {
			port.Protocol = "udp"
		}
		if !slices.Contains(ports, port) {
			ports = append(ports, port)
		}
	}
	return ports
}
