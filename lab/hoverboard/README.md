# Hoverboard lab

This lab shows the Hoverboard model of [Google Andromeda](https://www.usenix.org/conference/nsdi18/presentation/dalton) on one Linux computer. It sends real TCP between network namespaces. It uses only the Go standard library.

```text
VM (namespace) ── TUN ── vswitch, host 0 ─┬─ small flow ─> gateway ─> vswitch, host 1 ── TUN ── VM
                                          └─ large flow ────────────> vswitch, host 1
```

- The gateway knows the location of each VM. A host starts with no routes.
- A flow that sends 1 MB in one second gets a direct route. The route ends after 2 seconds without traffic.
- Each frame carries a virtual network ID, so two tenants can use the same IP addresses.

## Run

You need Linux, Go 1.26 or later, root, and `/dev/net/tun`. KVM is not necessary.

```bash
go build -o hoverboard . && sudo ./hoverboard
go test ./...    # root is not necessary
```

## Limits

- The hosts are goroutines in one process, and the underlay is UDP on loopback. The speeds are not the speeds of a real network.
- The VMs are namespaces and not microVMs. Firecracker reads and writes the TAP device itself, so `vm.go` needs a different port for it. The switch and the gateway do not change.
- The gateway is one goroutine. If it stops, new and small flows stop.
- The underlay has no encryption and no authentication. A sender with a false UDP address can send packets to a VM.
- A VM cannot move to a different host. A move must also remove the old direct routes.
- There is no DHCP, no firewall rule, and no path to the internet.

## Files

| File | Content |
|---|---|
| `gateway.go` | The hoverboard: locations, flow sizes, direct routes |
| `vswitch.go` | The network of one host |
| `wire.go` | The frame format |
| `vm.go` | Namespace and TUN device |
| `lab.go`, `main.go` | The cloud and the scenario |
