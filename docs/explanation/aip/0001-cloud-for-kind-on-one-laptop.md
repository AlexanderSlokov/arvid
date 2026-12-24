# AIP 0001: A cloud for Kind on one laptop

- **Status:** Accepted on 2026-12-21
- **Author:** Aleksandr Slokov
- **Drafted with:** Claude
- **Created:** 2026-12-21
- **Changed by:** [AIP 0002](0002-clusters-in-microvms.md) on 2026-12-24

An Arvid Improvement Proposal (AIP) records an idea, the proposed direction, and the reasons for it.

## Summary

Arvid gives Kind clusters the infrastructure that GKE gives to its clusters, on one laptop. You start Arvid one time with `docker compose up -d`. Arvid then finds each `LoadBalancer` Service and Gateway, and opens its ports on the host. If you permit it, computers and telephones on the same LAN can also connect. You do not use `kubectl port-forward`.

## The idea

This section records the intent of the author.

### Problem

On Windows, a Kind workload is behind many layers: Kind, Docker, WSL2, and Windows. These layers cause two problems:

- You must use `kubectl port-forward` to connect to a workload.
- You must build the infrastructure by hand each time you want to test a new topology.

### Goal

Think of Kind as GKE. Arvid is then the Google Cloud around it, on a laptop.

The primary need is to install applications such as Vault, Windmill, and GitLab in Kind, and to connect to their Services from these locations:

- The host.
- Other devices on the same LAN as the host.

Direct access to Pod IP addresses is not necessary.

### Limits

- Arvid operates on one machine.
- Arvid operates in containers. It does not depend on software or settings of the host operating system, because these are different on each host.
- Arvid must not become OpenStack, and it must not need a tool such as Kolla-Ansible.

## Decisions

The author made these decisions on 2026-12-21.

| Subject | Decision |
|---|---|
| Primary research subject | Traffic from outside into Kind: load balancer, Ingress, Gateway API, and API gateway |
| Installation | One Docker Compose project |
| Path from the host | Ports that Docker publishes. Do not use `--network host` or the `mirrored` network mode of WSL2 |
| First hosts | Windows with WSL2, and Ubuntu |
| Ports of cloud-provider-kind | Keep the guard, which moves them from `0.0.0.0` to `127.0.0.1` |
| Interfaces | The Arvid API is the only path to read and change Arvid. The web console, the `arvid` command, and a Terraform provider are its clients. The web console can change Arvid components. Decided on 2026-12-22 |
| Scope of Arvid | Arvid manages Kind clusters and the access to them. [AIP 0002](0002-clusters-in-microvms.md) adds microVM clusters on 2026-12-24. Arvid does not wrap the Kubernetes API of a cluster. Users manage workloads with Kubernetes tools. Decided on 2026-12-22 |
| User choices | Arvid trusts the user. It does not add confirmations or warnings before an action that opens a network path. Decided on 2026-12-22 |
| Container runtime | Docker Desktop with the WSL2 backend. If it does not operate, use Docker Engine |
| Language | Go |
| KServe, service discovery, and service mesh | Possible later intents. They are not in the prototype |
| Project name | Arvid |

## Proposed direction

The author accepted this direction. The details can change after the tests.

### Structure

```text
docker compose up -d        (Docker network "kind")
├── guard (Go)              keeps cloud-provider-kind ports on 127.0.0.1
├── cloud-provider-kind     gives EXTERNAL-IP, Ingress, and Gateway API
└── port-exposer (Go)       monitors Services and Gateways
      ├── forwarder         port 443  ─> Gateway ─> Vault, Windmill, GitLab
      └── forwarder         port 2222 ─> load balancer ─> GitLab SSH
```

- **cloud-provider-kind** supplies the load balancers for Kind clusters. [Version 0.9.0 and later](https://kind.sigs.k8s.io/docs/user/ingress/) also supply Ingress. Arvid does not replace these functions for Kind clusters. For microVM clusters, Arvid supplies the load balancer ([AIP 0002](0002-clusters-in-microvms.md)).
- **guard** is a small proxy between cloud-provider-kind and the Docker socket. cloud-provider-kind publishes each load balancer on `0.0.0.0`, which opens it to the LAN. The guard changes this address to `127.0.0.1`.
- **port-exposer** is the new component. For each load balancer, it makes a small forwarder container that publishes the correct ports. When you delete the load balancer, it deletes the forwarder.

Each component is a separate Compose service. This makes logs, restarts, and updates independent.

The components do not need privileged mode. For Kind clusters, they need only the Docker socket, which gives almost full control of Docker. MicroVM runners need more permissions, but not privileged mode ([AIP 0002](0002-clusters-in-microvms.md)). This is acceptable for a personal computer, but not for a shared server.

### HTTP and TCP

- **HTTP and HTTPS:** All applications use one port on one address. The Gateway selects the application by its host name. A new application needs a new name and not a new port.
- **Other TCP and UDP:** A host name cannot select the application in most of these protocols. Each application needs its own port or address. SSH for GitLab is an example.

Arvid does not select a different port automatically when a port is in use, because the URL would change. It reports the conflict on the Service.

### Access scope

| Scope | Published address | Access |
|---|---|---|
| `host` (default) | A loopback address, such as `127.0.0.1` | Only the host |
| `lan` | The LAN address of the host | All devices on the LAN |

An annotation on the Service or the Gateway selects `lan`. The default is `host`. The user decides which applications open to the LAN, and Arvid does not ask for a confirmation.

### Names

- **On the host:** Use `*.localhost`. Browsers send these names to the host without a DNS change. Other tools can behave differently.
- **On the LAN:** `*.localhost` does not operate, because each device uses it for itself. A name such as `vault.192.168.50.10.sslip.io` contains the address, so devices do not need a DNS change. It needs an internet connection, and some routers reject it.

### Gateway controllers

Most gateway controllers make a `LoadBalancer` Service to receive traffic. Thus, Arvid can open the ports of a different controller without special code.

Do not use Ingress NGINX as the default. The Kubernetes project [retired it in March 2026](https://www.kubernetes.io/blog/2025/11/11/ingress-nginx-retirement/), and it no longer gets security fixes.

## First test results

We made these tests on 2026-12-21 on the author's laptop, from Windows. We made the forwarders by hand. Versions: Docker Desktop 4.103.0 with Docker Engine 29.10.2, Kind 0.33.0, Kubernetes 1.37.0, and cloud-provider-kind 0.12.0.

| Test | Result |
|---|---|
| Connect to the load balancer IP address `172.18.0.5` | Failed: timeout |
| HTTP to published ports `127.0.0.5:80` and `127.0.0.6:80` | Passed. Two addresses can use the same port |
| UDP to published port `127.0.0.6:18081` | Passed |
| UDP to published port `127.0.0.6:5353` | Failed. A Windows process used the port |
| Client address that the Pod sees | `10.244.0.1`. The address of the client is lost |
| Access from a second device on the LAN | Not tested |
| Ports that cloud-provider-kind opens by itself | `0.0.0.0` with a random port, for the load balancer and the Envoy admin port. Windows Firewall permits Docker on public networks |

The WSL2 virtual machine has approximately 7.6 GB of memory. This is possibly not sufficient for GitLab. Use small applications, such as Vault, for the first tests.

## MVP results

We made these tests on 2026-12-21, on the same laptop and with one cluster.

| Test | Result |
|---|---|
| A new `LoadBalancer` Service opens on the host | Passed, approximately 2 seconds after it gets its address |
| The port closes after you delete the Service | Passed |
| Two Services want the same port | Passed. The second one gets a warning, and opens after you delete the first one |
| You change the port of a Service | Passed. The old port closes and the new port opens |
| You start Arvid again | Passed. Open ports continue to operate |
| cloud-provider-kind stops without its cleanup, as when the computer stops | Failed on 2026-12-22: Gateways gave empty replies. Fixed. Refer to `CHANGELOG.md` |
| All published ports use `127.0.0.1` | Passed |
| 200 MB download through a forwarder | Passed. The checksum is correct. The speed was approximately 120 MB/s |
| Vault through a Gateway at `vault.localhost` | Passed |
| An Ingress and a Gateway at the same time | Failed. Refer to the text below |

cloud-provider-kind makes its own Gateway for an Ingress, in the namespace of the Ingress. This Gateway and the Gateway of the user both want port 80, and only one can have it. To use both, Arvid must select the Gateway by the host name of the request. This is the primary open design question. `BACKLOG.md` contains the task.

## Research questions

Each question needs a test and not only a document.

1. **LAN access:** Can a second device on the LAN connect to a published port? Does Windows Firewall prevent it?
2. **Stability:** Do the address and the port stay the same after you create the Service or the cluster again?
3. **Service changes:** The cloud-provider-kind README says that it does not support port changes on an existing Service. What occurs when a gateway controller adds a listener and changes the ports of its Service?
4. **Client address:** Can the workload get the correct client IP address, for example with PROXY protocol or the `X-Forwarded-For` header?
5. **TLS:** Do TLS termination at the Gateway and TLS passthrough to the workload operate correctly? Which certificate does a LAN device accept?
6. **Protocols:** Do WebSocket, gRPC, HTTP/2, and long connections operate through the full path?
7. **More than one controller:** Can two gateway controllers operate in one cluster?
8. **Differences from GKE:** Which manifests for GKE do not operate without changes, and why?

### Entry methods to compare

| Method | Reason for the test |
|---|---|
| `LoadBalancer` Service | Base for the other methods |
| Ingress | Many Helm charts use it |
| Gateway API: `HTTPRoute`, `GRPCRoute` | The replacement that Kubernetes recommends for Ingress |
| Gateway API: `TLSRoute`, `TCPRoute` | Passthrough and protocols that are not HTTP. Support is different for each controller |
| API gateway | Authentication, rate limits, and request changes |

For the second controller, compare Envoy Gateway, Traefik, and Kong. Use the [Gateway API conformance reports](https://gateway-api.sigs.k8s.io/implementations/) to select one.

## Risks

- **The host firewall prevents LAN access.** A container cannot change Windows Firewall. The user must possibly permit the connection one time.
- **A host process already uses the port.** Arvid can only report this conflict.
- **`EXTERNAL-IP` is not the address that you use from the host.** `kubectl get service` shows the address in the Docker network. Arvid must show the correct URL in a clear location.
- **cloud-provider-kind does not permit a necessary function.** Arvid must then contribute a change to that project or supply its own load balancer.

## Prototype sequence

The prototype uses one cluster.

1. **Open ports automatically.** Done when a new `LoadBalancer` Service is available on the host after `docker compose up -d`, with no more commands, and its port closes after you delete the Service.
2. **Share one port between applications.** Done when two applications open in a browser on the host through one Gateway and one port.
3. **Permit LAN access.** Done when a second device on the LAN opens an application with the `lan` scope and cannot open an application with the `host` scope.
4. **Answer the research questions.** Done when each question has a test and a recorded result in `docs/references/`.

Do steps 1 and 2 on Windows and on Ubuntu with the same Compose file.

## Possible later intents

These items are not commitments. Each one needs its own proposal.

- FRR as a simulated Google Cloud Router, with BGP to a network plugin such as Cilium. BGP is not necessary to open ports.
- KServe, with a simulated GPU through [fake-gpu-operator](https://docs.nvidia.com/nvcf/fake-gpu-operator). This simulation applies to scheduling and not to CUDA code.
- Service discovery and service mesh, for example Consul.
- Two or more connected clusters, a topology file, and simulated latency and packet loss. A test showed that a Docker Desktop container can use `tc netem`.
- Disks that stay after you delete a cluster. The prototype uses the default storage of Kind.
- macOS hosts.

Virtual machines are not planned, except microVMs that operate one cluster each ([AIP 0002](0002-clusters-in-microvms.md)). Identity and access management is not planned. The web console, the Arvid API, and declarative configuration are in `ROADMAP.md`.

## Rejected alternatives

- **WireGuard tunnel.** It gives direct access to Pod and load balancer addresses, but the author does not need this. One end of the tunnel must operate on Windows and not in a container. Each LAN device must also have WireGuard or a route.
- **`mirrored` network mode of WSL2.** It is a Windows setting that changes the network of all WSL2 distributions. Published ports do not need it.
- **`--network host`.** With Docker Desktop, this is the network of the Docker virtual machine and not of Windows. The same Compose file would operate differently on Ubuntu.
- **`kubectl port-forward`.** You must start it by hand for each workload.
- **Port mapping of cloud-provider-kind.** It uses a temporary host port, so the URL is not stable.
- **OpenStack.** It is too large for one laptop.
