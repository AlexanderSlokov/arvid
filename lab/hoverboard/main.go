// Command hoverboard is a lab for the Hoverboard model of Google Andromeda.
// It sends real TCP between network namespaces on simulated hosts.
package main

import (
	"fmt"
	"os"
	"time"
)

const (
	redNetwork   = 100
	blueNetwork  = 200
	transferSize = 256 << 20
	offloadBytes = 1 << 20
	idleTime     = 2 * time.Second
)

func main() {
	if err := runScenario(); err != nil {
		fmt.Fprintln(os.Stderr, "hoverboard:", err)
		os.Exit(1)
	}
}

type tenants struct {
	redClient, blueClient *VM
}

func bootTenants(lab *Lab) (started tenants, err error) {
	plan := []struct {
		host     int
		vni      uint32
		ip, name string
		save     **VM
	}{
		{0, redNetwork, "10.0.0.1", "red-client", &started.redClient},
		{1, redNetwork, "10.0.0.2", "red-server", nil},
		{2, redNetwork, "10.0.0.3", "red-secret", nil},
		{0, blueNetwork, "10.0.0.1", "blue-client", &started.blueClient},
		{1, blueNetwork, "10.0.0.2", "blue-server", nil},
	}
	for _, entry := range plan {
		vm, err := lab.Boot(entry.host, entry.vni, entry.ip, entry.name)
		if err != nil {
			return started, err
		}
		if entry.save != nil {
			*entry.save = vm
		}
	}
	return started, nil
}

func runScenario() error {
	lab, err := NewLab(3, offloadBytes, idleTime)
	if err != nil {
		return err
	}
	vms, err := bootTenants(lab)
	if err != nil {
		return err
	}
	for _, step := range []func(*Lab, tenants) error{showIsolation, showSmallFlow, showLargeFlow, showExpiry, showNoOffload} {
		if err := step(lab, vms); err != nil {
			return err
		}
	}
	return nil
}

func showIsolation(_ *Lab, vms tenants) error {
	fmt.Println("1. Two tenants use the same IP addresses")
	red, err := vms.redClient.AskName("10.0.0.2")
	if err != nil {
		return err
	}
	blue, err := vms.blueClient.AskName("10.0.0.2")
	if err != nil {
		return err
	}
	fmt.Printf("   red  asks 10.0.0.2 -> %s\n   blue asks 10.0.0.2 -> %s\n", red, blue)
	// Red must get an answer first. If not, no answer to blue proves nothing.
	secret, err := vms.redClient.AskName("10.0.0.3")
	if err != nil {
		return err
	}
	fmt.Printf("   red  asks 10.0.0.3 -> %s\n", secret)
	if leaked, err := vms.blueClient.AskName("10.0.0.3"); err == nil {
		return fmt.Errorf("isolation failed: blue got %q, expected no answer", leaked)
	}
	fmt.Println("   blue asks 10.0.0.3 -> no answer")
	return nil
}

func showSmallFlow(lab *Lab, vms tenants) error {
	rtt, err := vms.redClient.MedianRTT("10.0.0.2", 2000)
	if err != nil {
		return err
	}
	fmt.Printf("\n2. Small flow: stays on the gateway\n   median RTT %v, direct routes on host 0: %d\n", rtt, routeCount(lab))
	return nil
}

func showLargeFlow(lab *Lab, vms tenants) error {
	host := lab.Hosts[0]
	gatewayBefore, directBefore := host.SentGateway.Load(), host.SentDirect.Load()
	speed, err := vms.redClient.Upload("10.0.0.2", transferSize)
	if err != nil {
		return err
	}
	viaGateway, direct := host.SentGateway.Load()-gatewayBefore, host.SentDirect.Load()-directBefore
	fmt.Printf("\n3. Large flow: gets a direct route\n   %.0f Mbit/s, %.2f MB through the gateway, %.0f MB direct\n",
		speed, float64(viaGateway)/1e6, float64(direct)/1e6)
	rtt, err := vms.redClient.MedianRTT("10.0.0.2", 2000)
	if err != nil {
		return err
	}
	fmt.Printf("   median RTT %v, direct routes on host 0: %d\n", rtt, routeCount(lab))
	return nil
}

func showExpiry(lab *Lab, _ tenants) error {
	time.Sleep(idleTime + 200*time.Millisecond)
	fmt.Printf("\n4. No traffic for %v\n   direct routes on host 0: %d\n", idleTime, routeCount(lab))
	return nil
}

func showNoOffload(_ *Lab, _ tenants) error {
	lab, err := NewLab(3, 0, idleTime)
	if err != nil {
		return err
	}
	vms, err := bootTenants(lab)
	if err != nil {
		return err
	}
	speed, err := vms.redClient.Upload("10.0.0.2", transferSize)
	if err != nil {
		return err
	}
	fmt.Printf("\n5. Same large flow, direct routes turned off\n   %.0f Mbit/s, all through the gateway\n", speed)
	return nil
}

func routeCount(lab *Lab) int {
	return lab.Hosts[0].ExpireRoutes(time.Now())
}
