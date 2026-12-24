# Roadmap

This file lists the capabilities of Arvid, with a phase and a target version for each. When a capability is divided into tasks, the tasks go into [BACKLOG.md](BACKLOG.md). [AIP 0001](docs/explanation/aip/0001-cloud-for-kind-on-one-laptop.md) and [AIP 0002](docs/explanation/aip/0002-clusters-in-microvms.md) give the reasons for the design.

## Principles

All capabilities follow these principles. `AGENTS.md` contains them as rules.

- **One API:** The Arvid API is the only path to read and change Arvid. The web console, the `arvid` command, and the Terraform provider are its clients. Each client can do what the API can do. OpenStack and Google Cloud use this model.
- **A console that operates:** The web console can read and change the components of Arvid. A user can set the console to read-only.
- **Scope:** Arvid manages clusters and the access to them. A cluster is a Kind cluster or a microVM cluster. It does not wrap the Kubernetes API of a cluster. Users manage workloads with Kubernetes tools, such as `kubectl` and Helm.
- **Trust:** Arvid trusts the user. It does not add confirmations or warnings before an action that opens a network path.
- **Last change applies:** When the web console, the `arvid` command, and Terraform change the same item, the last change applies. Arvid does not lock or merge changes. A user who wants Terraform to own the configuration sets the console to read-only. Cloudflare uses this model.

## Phases

| Phase | Target version | Capability | Status |
|---|---|---|---|
| 1. Open ports | 0.1.0 | Open load balancer ports on the host and on the LAN | Released |
| 1. Open ports | 0.1.1 | Share ports 80 and 443 between Gateways by host name | Planned. Tasks are in `BACKLOG.md` |
| 2. Operate | 0.2.0 | Arvid API | Planned |
| 2. Operate | 0.2.0 | Manage Kind clusters | Planned |
| 2. Operate | 0.2.0 | Web console that reads and changes Arvid | Planned |
| 2. Operate | 0.2.0 | `arvid` command for the same operations | Planned |
| 3. Isolate | 0.3.0 | Prototype microVM cluster, virtual network, and Stage 1 disk | Planned. First step is in `BACKLOG.md` |
| 3. Isolate | 0.3.0 | Publish the NixOS, Linux 6.18, and k0s guest image | Planned |
| 3. Isolate | 0.3.0 | Hoverboard virtual networks and network gateway | Planned |
| 3. Isolate | 0.3.0 | Manage microVM clusters and Stage 1 disks | Planned |
| 3. Isolate | 0.3.0 | Installer that checks Firecracker prerequisites on WSL 2 and Linux | Planned. Refer to AIP 0003 |
| 3. Isolate | 0.3.0 | Load balancers for microVM clusters | Planned |
| 4. Declare | 0.4.0 | Terraform provider and HCL configuration | Planned. Requests from use control the content |

## Phase 2: Operate

### Arvid API

The API is necessary for all other capabilities in phase 2 and phase 3.

- It gives the state of Arvid: clusters, open ports, forwarders, problems, and the status of the guard and cloud-provider-kind.
- It changes Arvid: for example, clusters, the scope of a Service or a Gateway, and the LAN address of the host.
- The exposer owns the allocation of host ports, so the exposer supplies this part of the API.
- Kubernetes keeps the intent for each workload, such as the `arvid.internal/scope` annotation. The API writes this intent to Kubernetes. It does not keep a second copy.

### Manage Kind clusters

- Create, list, and delete Kind clusters through the Arvid API.
- Arvid does not wrap the Kubernetes API of a cluster. After Arvid creates a cluster, the user connects to it with Kubernetes tools.

### Web console

- It follows Naughtian's Aurora System (Edition 1: Lapis Lazuli), as `AGENTS.md` tells. This means Go, `templ`, and `htmx` in the Arvid binary.
- It reads and changes Arvid through the Arvid API.
- A setting makes it read-only.
- By default, it listens on `127.0.0.1`. A setting makes it listen on other addresses, also on all addresses. For this mode, it supports TLS with client certificates, as the Docker API does with `--tlsverify`.

### `arvid` command

- It does the same operations as the web console, through the same API.

## Phase 3: Isolate

[AIP 0002](docs/explanation/aip/0002-clusters-in-microvms.md) defines this phase. A change for microVM clusters must not change how Kind clusters operate.

### Prototype microVM cluster, virtual network, and Stage 1 disk

- Run the seven steps of the prototype sequence in AIP 0002 one step at a time.
- Record the measured results for each step before the next step goes into `BACKLOG.md`.
- If the prototype does not pass step 3, stop this phase and keep Kind clusters only.

### Publish the NixOS, Linux 6.18, and k0s guest image

- Build a read-only root disk and Linux 6.18 kernel with `k0s`, its required container images, and the `vsock` guest agent.
- Publish the image for `linux/amd64` and `linux/arm64` so users do not install Nix.

### Hoverboard virtual networks and network gateway

- Isolate clusters in different virtual networks with Geneve frames, so two networks can use the same addresses.
- Offload large flows between runners with direct routes, and authenticate control messages from the gateway.
- Forward connections from the host and outbound NAT and DNS traffic to the internet through a userspace TCP/IP stack in the gateway.

### Manage microVM clusters and Stage 1 disks

- Create, start, stop, upgrade, roll back, and delete microVM clusters through the Arvid API, the `arvid` command, and the web console.
- Attach one sparse ext4 data disk to each microVM cluster and supply the `arvid` StorageClass.
- Start Arvid with its own internal Docker networks, and connect to the `kind` network dynamically when Kind clusters exist.

Dependencies: Arvid API, guest image, and Hoverboard virtual networks.

### Installer

[AIP 0003](docs/explanation/aip/0003-arvid-installer.md) defines the installer.

- Check Firecracker prerequisites on WSL 2 and Linux first.
- When Firecracker is missing, call Nix to install it first.
- If Nix is not available, download and install Firecracker directly.

### Load balancers for microVM clusters

- Supply `EXTERNAL-IP` addresses from outside the cluster through the Arvid cloud controller.
- Open microVM `LoadBalancer` Services on the host and on the LAN through `port-exposer`, and share ports 80 and 443 with Kind Gateways by host name.

Dependencies: Manage microVM clusters and Stage 1 disks.

## Phase 4: Declare

### Terraform provider and HCL configuration

You can write the configuration of Arvid in files, keep the files in Git, and apply them again on a different computer.

The content follows requests from use. When a user needs a resource or a field, the user requests it, and it goes into `BACKLOG.md`. Do not design the full schema before there is a request.

Dependencies: Arvid API.

## Later

[AIP 0001](docs/explanation/aip/0001-cloud-for-kind-on-one-laptop.md) and [AIP 0002](docs/explanation/aip/0002-clusters-in-microvms.md) list possible later intents, such as Stage 2 per-volume disks (after Firecracker removes the developer preview label from device hotplug), clusters with more than one microVM, BGP, KServe, and a service mesh. Each new capability needs its own AIP before it goes into this file.
