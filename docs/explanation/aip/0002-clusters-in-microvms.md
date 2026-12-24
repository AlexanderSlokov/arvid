# AIP 0002: Clusters in microVMs

- **Status:** Accepted on 2026-12-24
- **Author:** Aleksandr Slokov
- **Drafted with:** Claude
- **Created:** 2026-12-24
- **Changes:** [AIP 0001](0001-cloud-for-kind-on-one-laptop.md). Refer to "Changes to AIP 0001".

## Summary

Arvid gets a second type of cluster. Each cluster of this type operates in one Firecracker microVM, with its own kernel. Arvid supplies the network, the load balancer addresses, and the disks from outside the cluster, as Google Cloud does for GKE. The network follows the design of Google Andromeda. Kind clusters continue to operate as before.

## The idea

This section records the intent of the author.

### Problem

Kind is a test tool. Its maintainers [do not support it in production](https://groups.google.com/g/kubernetes-sig-testing/c/TatfsBPX2zQ), and it has no supported procedure for upgrades. All Kind nodes also share the kernel of the host.

Thus, Arvid can copy how you connect to GKE, but not how GKE operates a cluster: upgrades, disks, and isolation.

### Goal

- A user makes a cluster, stops it, starts it again, and keeps the data.
- A user upgrades a cluster, and can go back if the upgrade fails.
- A `LoadBalancer` Service and a `PersistentVolumeClaim` operate without more installation.
- More than one cluster operates on a laptop at the same time.
- Clusters in different virtual networks cannot connect to each other, and can use the same addresses.

### Limits

- Arvid operates on one machine.
- Arvid makes microVMs only for clusters. It does not supply virtual machines for other uses.
- A virtual network connects only clusters. It has no routers, subnets, or security groups that a user can configure.
- One cluster is one microVM. If the microVM stops, the cluster stops. There is no high availability.
- These clusters are for development and tests, and not for production.

## Decisions

The author made these decisions on 2026-12-24.

| Subject | Decision |
|---|---|
| Virtual machine monitor | Firecracker |
| Kubernetes distribution | k0s |
| Guest operating system | NixOS |
| Guest kernel | Linux 6.18 |
| Virtual network | The Hoverboard model of Google Andromeda, in the first version |
| Load balancer addresses | Arvid supplies them from outside the cluster |
| Disks | Arvid supplies them from outside the cluster, in two stages |
| Name of the StorageClass | `arvid`, in the two stages |

These items are proposals. The author did not decide them yet.

| Subject | Proposal |
|---|---|
| Image build | [microvm.nix](https://github.com/microvm-nix/microvm.nix) |
| Connection between Arvid and the guest | A small guest agent on vsock |
| Guest configuration at first start | Firecracker metadata service (MMDS) or vsock, without DHCP |
| Frame format of the virtual network | Geneve ([RFC 8926](https://www.rfc-editor.org/rfc/rfc8926)) |
| Host-to-cluster and NAT stack in the gateway | A userspace TCP/IP stack behind an Arvid interface, one instance for each virtual network |
| Control messages between the gateway and switches | A separate Unix socket for each runner, or an HMAC key on Geneve control frames |

## Proposed direction

### Structure

```text
docker compose up -d
├── port-exposer (Go)            opens ports on the host, as in AIP 0001
├── cloud controller (Go)        monitors Services, gives EXTERNAL-IP
├── network gateway (Go)         knows the location of each address
└── runner, one for each cluster
      ├── virtual switch (Go)    sends packets to the gateway or to a runner
      └── Firecracker
            ├── root disk        read-only: NixOS, k0s, guest agent
            └── data disk        read-write: cluster state and volumes
```

Each runner is a container. This keeps the rule of AIP 0001 that Arvid operates in containers. A runner needs `/dev/kvm`, `/dev/net/tun`, and the `NET_ADMIN` capability. If the network gateway uses a userspace TCP/IP stack, it needs no extra Linux capabilities and no `/dev/net/tun`; `NET_ADMIN` and `/dev/net/tun` stay the maximum permitted permissions if a kernel stack replaces it. The components of AIP 0001 do not need these permissions.

**Coexistence with Kind clusters**

- **Docker networks:** In AIP 0001, `compose.yaml` expects the external `kind` network to exist before Arvid starts. A user who uses only microVM clusters does not run `kind create cluster`. Arvid therefore defines its own Docker networks (one isolated underlay network for the gateway and runners, and one internal network for the exposer, forwarders, cloud controller, and gateway). Arvid connects to the `kind` network dynamically when Kind clusters exist.
- **Cluster names and state:** Cluster names, such as `midgard` and `asgard`, are unique across Kind clusters and microVM clusters so target keys and forwarder names never collide. Unlike a Kind cluster, a stopped microVM cluster has no active container. Arvid keeps one state volume for microVM cluster records (virtual network, assigned address, root image version, and data disk name). Only the Arvid API reads and changes this volume.
- **Separate cloud controllers:** Runner containers must not have `io.x-k8s.kind.*` labels, so `cloud-provider-kind` ignores them. The Arvid cloud controller watches only microVM clusters.

### Guest image and guest agent

- Arvid publishes the image for `linux/amd64` and `linux/arm64`. A user does not install Nix.
- The image contains k0s and all container images that k0s needs. The first start does not need an internet connection.
- The root disk is read-only. All data that changes is on the data disk.
- Each cluster makes its own certificates at its first start. Do not make clusters from a memory snapshot, because the copies would have the same certificates and tokens.
- At the first start, `k0s` writes `127.0.0.1`, `localhost`, the microVM address, and the internal gateway name into `spec.api.sans`. Without these names, `kubectl` on the host and the Arvid controllers fail TLS verification.
- The guest gets its host name, `/32` address, MTU (`1400`), DNS address, and API SANs from Firecracker MMDS or `vsock` before `k0s` starts. No DHCP server is necessary, and the root disk does not change.
- Enable `kvm-clock` in the guest kernel. When a laptop wakes from sleep, the guest clock can lag behind the host clock and break TLS checks and Kubernetes leases.
- Keep the `vsock` guest agent small. Put only work in it that cannot occur outside the guest:
  1. Apply the initial network and `k0s` configuration.
  2. Return `/var/lib/k0s/pki/admin.conf` after `k0s` starts, because the runner must not mount the read-write data disk while Firecracker uses it.
  3. Run a clean shutdown. Firecracker `SendCtrlAltDel` operates only on `x86_64` and does not exist on `arm64`.
  4. Synchronize the guest clock after the host wakes from sleep.
  5. Format and mount volume disks in stage 2.
- The Firecracker [kernel policy](https://github.com/firecracker-microvm/firecracker/blob/main/docs/kernel-policy.md) supports 6.18 guests from version 1.16.1. The minimum support period of 6.1 guests ended on 2026-09-02.

### Load balancer

This part operates fully outside the cluster.

1. The cloud controller finds a Service with the type `LoadBalancer`.
2. It takes an address from the load balancer range of the cluster's virtual network.
3. It adds the address to the source allow-list of the cluster's virtual switch.
4. It tells the network gateway which runner has this address.
5. It writes the address to `status.loadBalancer` of the Service. The user sees it as `EXTERNAL-IP`.

Step 3 must complete before step 5. If `status.loadBalancer` changes first, the virtual switch drops the first reply packets from the Service as a false source address.

When a user deletes a `LoadBalancer` Service or stops a cluster, Arvid removes the address from the gateway and sends a route-delete message to the switches. Arvid does not give that address to a different Service in the same virtual network for at least 30 seconds (the maximum life of a direct route).

The guest does not need more software. kube-proxy in the guest accepts traffic to this address through its `PREROUTING` rules. The guest adds one blackhole or reject route for the load balancer range, so packets to a closed port do not leave through the default route and loop between the runner and the gateway.

Each Service gets its own address, so two Services can use port 443 in the virtual network. In `port-exposer`, a target keeps `EXTERNAL-IP` for events and status, and uses a separate internal upstream (`<gateway>:<internal-port>`) for the forwarder. On the host, the port conflict of AIP 0001 stays until the backlog task "Share ports 80 and 443 between Gateways by host name" is complete. With that router, a Kind cluster (`midgard`) and a microVM cluster (`asgard`) can share ports 80 and 443 on the host by host name.

cloud-provider-kind supplies Gateway API and Ingress only for Kind clusters. In a microVM cluster, the user installs a Gateway controller, such as Envoy Gateway. The controller makes a `LoadBalancer` Service, and Arvid opens it.

### Disks

Arvid can make, keep, and delete a disk from outside. The format and mount steps must occur in the guest.

| | Stage 1 | Stage 2 |
|---|---|---|
| Design | One data disk for each microVM | One disk for each volume |
| Work of Arvid | Attach the disk before the start | Make the disk and attach it to a microVM that operates |
| Software in the guest | local-path-provisioner | A CSI node plugin of Arvid |
| Size limit for each volume | No | Yes |
| Move a volume to a different cluster | No | Yes |

Stage 1 makes each data disk as a sparse ext4 file with journaling and `discard`. Thus, an empty cluster uses little disk space on the host. At each start, the guest runs `fsck.ext4 -p` before it mounts the data disk and starts `k0s`.

Stage 2 needs [device hotplug](https://github.com/firecracker-microvm/firecracker/blob/main/docs/device-hotplug.md) in Firecracker. This function is a developer preview. Do not start stage 2 before Firecracker removes this label.

The StorageClass name stays the same, so manifests do not change. Volumes from stage 1 do not move automatically. The user must copy their data.

### Virtual network

The design follows the Hoverboard model of [Google Andromeda](https://www.usenix.org/conference/nsdi18/presentation/dalton). In this model, a gateway carries small flows, and large flows get a direct route. Each runner has the function of one Andromeda host.

```text
microVM ── TAP ── virtual switch ─┬─ small flow ─> network gateway ─> virtual switch ── TAP ── microVM
                                  └─ large flow ────────────────────> virtual switch ── TAP ── microVM
```

**Reasons for this design**

Arvid has one host, so it does not need this design for scale. The design has these advantages:

- Arvid shows how the network of Google Cloud operates, and not only how to connect to it.
- A new cluster changes one table in the gateway. The other runners do not change.
- A direct route removes one step from large flows.

**Networks and address ranges**

- Each virtual network has a number, the VNI. The virtual switch writes the VNI on each packet. A guest cannot select it.
- A cluster is in one network. If the user does not select a network, the cluster goes into the network `default`.
- Two networks can use the same addresses. They cannot connect to each other.
- `k0s` uses `10.244.0.0/16` for Pods and `10.96.0.0/12` for `ClusterIP` Services by default. To prevent address conflicts in the guest, each virtual network uses non-overlapping default ranges: `100.64.0.0/20` for microVMs (with `100.64.0.1` as the virtual gateway and DNS address) and `100.64.16.0/20` for `LoadBalancer` Services.

**Packet path**

1. The guest has a `/32` address on its interface and a point-to-point default route to `100.64.0.1`, as in Google Compute Engine. Thus, the guest sends packets for other clusters in the same virtual network to the runner instead of making unanswered on-link ARP requests.
2. The guest sends an Ethernet frame through its TAP device to the kernel of the runner.
3. The runner kernel answers ARP on the TAP device and forwards the IP packet through a TUN device to the virtual switch. Strict reverse-path filtering (`rp_filter`) is off on the TAP device so replies from `LoadBalancer` addresses pass.
4. The virtual switch checks the source address. It drops the packet if the address does not belong to this cluster.
5. If there is a direct route, the switch sends the packet to the other runner. If not, it sends the packet to the gateway.
6. The gateway finds the runner in its table and forwards the packet. It drops a packet to an unknown address.
7. On the receiving runner, one policy route sends every IP packet from the TUN device to the microVM address on the TAP device. Thus, the runner kernel does not need a new route each time a `LoadBalancer` Service starts or stops.

The addresses of a cluster are the address of its microVM and all its load balancer addresses. A reply from a Service has the load balancer address as its source. If the switch permits only the microVM address, no load balancer operates.

**Direct routes**

- The gateway counts the bytes of each `(VNI, source IP, destination IP)` pair in a fixed window, and removes old windows so memory use stays bounded. When a flow is large, the gateway sends a direct route to the runner.
- The start values are 1 MB in one second for a large flow, and 2 seconds without traffic to remove a route.
- A route also has a maximum life of 30 seconds, also when it is in use. Then the traffic goes through the gateway again. Thus, an old route cannot stay after a cluster stops or moves.
- Only the gateway can add or remove a route or change a source allow-list. Because each runner has `NET_ADMIN` on the underlay network, a runner could forge the UDP source address of the gateway. Arvid therefore sends control messages over a separate Unix socket mounted into each runner, or authenticates Geneve control frames with a random HMAC key generated at start.

**Frames**

Runners and the gateway send frames on a separate Docker network, and no other container connects to it. The frames have no encryption, because they do not leave the computer. Geneve makes the frames readable in `tcpdump` and Wireshark. The guest MTU is 1400 bytes, so that a frame fits into 1500 bytes.

**From the host to a cluster**

A forwarder cannot connect to an address in a virtual network. Also, a container with only `NET_ADMIN` cannot call `unshare(CLONE_NEWNET)` to make network namespaces, because Linux requires `CAP_SYS_ADMIN` for new namespaces.

Instead, the network gateway uses a userspace TCP/IP Go library (such as the `tcpip` package of gVisor, behind an Arvid interface) on the host, with one stack instance for each virtual network. The NixOS guest image does not contain the gVisor container runtime (`runsc`); the guest uses its Linux 6.18 kernel. Overlapping addresses in different networks stay separate without kernel namespaces or `/dev/net/tun` in the gateway. For each open TCP or UDP port, the gateway listens on one internal port and connects it to the load balancer address in that network's userspace stack. The forwarder of AIP 0001 uses this internal port as its upstream and does not change.

The Kubernetes API of each cluster uses the same path. The gateway publishes the cluster API only on `127.0.0.1` for `kubectl`, and on the internal Arvid network for the cloud controller and `port-exposer`.

**From a cluster to the internet and DNS**

When a cluster sends traffic to an address outside its virtual network, the userspace stack of the gateway opens a normal outbound TCP or UDP connection on the Docker network of the gateway. Thus, the gateway supplies NAT without `iptables` or `NET_ADMIN`. Queries to `100.64.0.1:53` forward to the DNS resolvers of the gateway container, so the cluster can download images and use the DNS settings of the host.

**When the gateway stops**

New flows, small flows, and all connections from the host stop. Large flows continue until their route ends. After a restart, the gateway builds its table again from the state of Arvid.

**Lab results**

A lab on 2026-12-24 tested the gateway, the switch, and direct routes with real TCP. It used network namespaces, and not microVMs. All parts operated in one process on one machine. The lab code is in [lab/hoverboard](../../../lab/hoverboard).

| Test | Result |
|---|---|
| Two networks use the same addresses | Passed. Each client got the server in its own network |
| Connect to an address in a different network | Passed. There was no answer |
| Transfer of 256 MiB with direct routes | Approximately 1 MB went through the gateway. The speed was 1.9 to 2.5 Gbit/s |
| The same transfer without direct routes | 1.6 to 1.9 Gbit/s |
| Route after 2 seconds without traffic | Removed |
| Packet with a false source address | Dropped |
| Route from a sender that is not the gateway | Rejected |

The lab did not test Geneve, the maximum life of a route, the path from the host, or the path to the internet.

### Upgrade

1. Stop the microVM cleanly through the `vsock` guest agent.
2. Copy the data disk with a reflink or sparse copy, so empty blocks do not use extra disk space.
3. Start the microVM with the new root disk.
4. Wait until the Kubernetes API answers and the Node reaches `Ready`, up to a fixed timeout.
5. If the cluster is not ready before the timeout, stop the microVM and start the old root disk with the copy of the data disk.

Always go back with the two disks together. An old Kubernetes version possibly cannot read data that a new version wrote. Upgrade one Kubernetes minor version at a time. Keep the backup copy until the user confirms the upgrade or starts the next upgrade.

The cluster does not answer during the upgrade.

### Windows

Firecracker operates only on Linux with KVM. On Windows, it needs nested virtualization in WSL2. We did not test this with Docker Desktop.

If it does not operate, microVM clusters are available only on Linux, and Windows users continue with Kind.

## Changes to AIP 0001

| Text in AIP 0001 | Change |
|---|---|
| Virtual machines are not planned | Arvid makes microVMs, but only for clusters |
| Arvid manages Kind clusters and the access to them | Arvid manages Kind clusters and microVM clusters, and the access to them |
| Arvid does not replace the load balancers of cloud-provider-kind | This stays correct for Kind clusters. Arvid supplies the load balancer for microVM clusters |
| The components do not need privileged mode | This stays correct. Runners (and the network gateway, if a kernel stack replaces the userspace stack) need more permissions than the other components, but not privileged mode |
| Arvid must not become OpenStack | No change. A user can select the virtual network of a cluster, and can configure nothing else in the network |

`AGENTS.md` and `ROADMAP.md` got the same scope change on 2026-12-24.

## Research questions

Each question needs a test and not only a document.

1. **KVM on Windows:** Can a container in Docker Desktop open `/dev/kvm`?
2. **Memory:** How much memory does one empty cluster use? The k0s documentation gives a minimum of [1 GB](https://docs.k0sproject.io/head/system-requirements/) for one node. The WSL2 virtual machine of AIP 0001 has approximately 7.6 GB.
3. **Kernel:** Which kernel options does k0s need that the Firecracker example configuration does not have?
4. **Load balancer:** Does kube-proxy accept traffic to the load balancer address without a change in the guest?
5. **Data safety:** Does the cluster start correctly after the microVM stops without a shutdown?
6. **Network speed:** What is the speed between two microVMs, with and without direct routes? Each packet goes through the kernel and the virtual switch.
7. **Address translation in the guest:** Does k0s (with Kube-Router) translate the addresses of all Pods to the microVM address before traffic leaves the microVM, also when two clusters use the same Pod CIDR? If not, the source check drops the traffic.
8. **Nix:** How long does a new contributor need to build the image?
9. **Userspace stack in the gateway:** What are the speed and memory use of TCP, UDP, WebSocket, and DNS through the userspace TCP/IP stack of the gateway, and does this design remove `NET_ADMIN` and `/dev/net/tun` from the gateway completely?
10. **Architectures and laptop sleep:** Do `vsock` shutdown and guest clock synchronization after laptop sleep operate on both `linux/amd64` and `linux/arm64`?

## Risks

- **`/dev/kvm` is not available on Windows.** The primary laptop then cannot operate this function. Test this first.
- **Some components have more permissions.** `NET_ADMIN` and `/dev/kvm` increase the damage that a defect can cause. Give `/dev/kvm` only to runners. Give `NET_ADMIN` and `/dev/net/tun` only to runners (and to the network gateway only if a kernel stack replaces the userspace stack). Authenticate all control messages to switches so a runner with `NET_ADMIN` cannot forge routes.
- **The network is the largest new part.** Arvid must maintain a data plane. If direct routes cause defects, turn them off. All traffic then goes through the gateway, and the clusters continue to operate.
- **The gateway is a single point of failure.** This is acceptable on a laptop.
- **Nix is difficult for new contributors.** If it stops the work, propose Buildroot in a new AIP.
- **Arvid maintains an operating system image.** Security updates for the kernel, NixOS, and k0s become the work of Arvid.
- **The scope grows.** Two types of cluster need two sets of tests. If the prototype does not pass step 3, stop, and keep Kind only.

## Prototype sequence

1. **Find KVM.** Done when a container opens `/dev/kvm` on Ubuntu, and the result on Windows is recorded.
2. **Start one cluster by hand.** Done when `kubectl get nodes` shows `Ready` for k0s in Firecracker.
3. **Keep data.** Done when a `PersistentVolumeClaim` with the `arvid` class keeps its data after a restart and after an upgrade.
4. **Connect two microVMs through the gateway.** Done when two clusters in one network connect. Two clusters in different networks, with the same addresses, must not connect.
5. **Add direct routes.** Done when a large transfer uses a direct route, and the route ends after the cluster stops.
6. **Open a port.** Done when a `LoadBalancer` Service gets an `EXTERNAL-IP` and opens on the host with no more commands.
7. **Operate two clusters.** Done when two clusters use port 443 on different load balancer addresses, and the memory use is recorded.

Steps 1 and 2 do not change the code of Arvid.

## Possible later intents

These items are not commitments. Each one needs its own proposal.

- Clusters with more than one microVM.
- Virtual networks between more than one computer. This needs encryption and authentication of the frames.
- A native Windows version without WSL2, for example with libkrun.

## Rejected alternatives

- **KubeSolo.** It uses less memory, but it has [no scheduler](https://kubesolo.pages.dev/documentation) and is not CNCF-certified. A Pod that does not fit is rejected and does not wait. This is different from GKE.
- **k3s.** It includes a load balancer and a volume provisioner, but Arvid supplies these functions. Its documented minimum is [2 GB](https://docs.k3s.io/installation/requirements) for a server. It is the alternative if k0s does not operate.
- **Talos Linux.** It includes its own Kubernetes installation, so you cannot select the distribution. A control plane needs 2 GiB or more.
- **Kind in a microVM.** It adds Docker and one more layer, and it does not solve upgrades.
- **A new virtual machine monitor.** Docker [made one](https://www.docker.com/blog/why-microvms-the-architecture-behind-docker-sandboxes/) to operate on Windows, macOS, and Linux. This is too much work for this project.
- **One Docker bridge for all clusters.** It is simpler, but clusters cannot use the same addresses. It also does not show how a cloud network operates.
- **OpenStack Neutron.** It has a larger API than Arvid needs, and it brings the OpenStack services that AIP 0001 rejects.
- **Buildroot.** It makes a smaller image, but microvm.nix already builds NixOS images for Firecracker.
- **The load balancer in the guest.** It usually gives the address of the node, so two Services cannot use the same port.
