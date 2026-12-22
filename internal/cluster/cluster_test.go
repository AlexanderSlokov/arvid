package cluster

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/AlexanderSlokov/arvid/internal/dockerapi"
	"github.com/AlexanderSlokov/arvid/internal/expose"
)

const adminConfig = `{"apiVersion":"v1","kind":"Config","current-context":"a",
"contexts":[{"name":"a","context":{"cluster":"a","user":"a"}}],
"clusters":[{"name":"a","cluster":{"server":"https://127.0.0.1:1"}}],"users":[{"name":"a","user":{}}]}`

func loadBalancer(name, address string) *corev1.Service {
	service := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Annotations: map[string]string{expose.ScopeAnnotation: "lan"}},
		Spec: corev1.ServiceSpec{Type: corev1.ServiceTypeLoadBalancer, Ports: []corev1.ServicePort{
			{Port: 80, Protocol: corev1.ProtocolTCP}, {Port: 53, Protocol: corev1.ProtocolUDP}, {Port: 9, Protocol: corev1.ProtocolSCTP}}},
	}
	if address != "" {
		service.Status.LoadBalancer.Ingress = []corev1.LoadBalancerIngress{{IP: address}}
	}
	return service
}

func TestListServicesReturnsOnlyReadyLoadBalancers(t *testing.T) {
	internal := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "internal", Namespace: "default"}}
	client := fake.NewClientset(loadBalancer("ready", "172.18.0.5"), loadBalancer("pending", ""), internal)
	targets, err := listServices(t.Context(), client, "dev")
	if err != nil || len(targets) != 1 {
		t.Fatalf("got %v and error %v, expected one target", targets, err)
	}
	got := targets[0]
	if got.Key() != "dev/Service/default/ready" || got.Address != "172.18.0.5" || got.Scope != "lan" {
		t.Errorf("got %+v, expected the ready Service with its address and scope", got)
	}
	if len(got.Ports) != 2 || got.Ports[1].String() != "53/udp" {
		t.Errorf("got ports %v, expected TCP 80 and UDP 53", got.Ports)
	}
}

func TestListGatewaysRemovesDuplicatePorts(t *testing.T) {
	gateway := &unstructured.Unstructured{}
	if err := gateway.UnmarshalJSON([]byte(`{"apiVersion":"gateway.networking.k8s.io/v1","kind":"Gateway",
		"metadata":{"name":"apps","namespace":"default"},
		"spec":{"listeners":[{"port":80,"protocol":"HTTP"},{"port":443,"protocol":"HTTPS"},{"port":443,"protocol":"HTTPS"}]},
		"status":{"addresses":[{"type":"IPAddress","value":"172.18.0.7"}]}}`)); err != nil {
		t.Fatal(err)
	}
	kinds := map[schema.GroupVersionResource]string{gatewayResource: "GatewayList"}
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), kinds)
	// Create uses the correct resource name. The constructor guesses "gatewaies".
	if _, err := client.Resource(gatewayResource).Namespace("default").Create(t.Context(), gateway, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	targets, err := listGateways(t.Context(), client, "dev")
	if err != nil || len(targets) != 1 || targets[0].Address != "172.18.0.7" || len(targets[0].Ports) != 2 {
		t.Fatalf("got %+v and error %v, expected one Gateway with two ports", targets, err)
	}
}

func TestNodeConfigUsesNodeName(t *testing.T) {
	config, err := nodeConfig([]byte(adminConfig), "dev-control-plane")
	if err != nil || config.Host != "https://dev-control-plane:6443" {
		t.Fatalf("got %v and error %v, expected the node host", config, err)
	}
}

func TestFirstNodePerCluster(t *testing.T) {
	labels := map[string]string{clusterNameLabel: "dev"}
	nodes := []dockerapi.Container{{Names: []string{"/dev-control-plane2"}, Labels: labels}, {Names: []string{"/dev-control-plane"}, Labels: labels}}
	if got := firstNodePerCluster(nodes)["dev"].Name(); got != "dev-control-plane" {
		t.Errorf("got %q, expected dev-control-plane", got)
	}
}

func TestReportNeedsKnownCluster(t *testing.T) {
	if err := NewRegistry(nil).Report(t.Context(), expose.Target{Cluster: "unknown"}, "message", true); err == nil {
		t.Error("got no error, expected an error for an unknown cluster")
	}
}

func TestNewEventForGatewayProblem(t *testing.T) {
	event := newEvent(expose.Target{Kind: "Gateway", Name: "apps"}, "message", true, metav1.Time{})
	if event.Type != corev1.EventTypeWarning || event.InvolvedObject.APIVersion != "gateway.networking.k8s.io/v1" {
		t.Errorf("got %+v, expected a warning for a Gateway", event)
	}
}
