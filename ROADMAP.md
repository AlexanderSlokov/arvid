# Roadmap

This file lists the capabilities of Arvid, with a phase and a target version for each. When a capability is divided into tasks, the tasks go into [BACKLOG.md](BACKLOG.md). [AIP 0001](docs/explanation/aip/0001-cloud-for-kind-on-one-laptop.md) gives the reasons for the design.

## Principles

All capabilities follow these principles. `AGENTS.md` contains them as rules.

- **One API:** The Arvid API is the only path to read and change Arvid. The web console, the `arvid` command, and the Terraform provider are its clients. Each client can do what the API can do. OpenStack and Google Cloud use this model.
- **A console that operates:** The web console can read and change the components of Arvid. A user can set the console to read-only.
- **Scope:** Arvid manages Kind clusters and the access to them. It does not wrap the Kubernetes API of a cluster. Users manage workloads with Kubernetes tools, such as `kubectl` and Helm.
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
| 3. Declare | 0.3.0 | Terraform provider and HCL configuration | Planned. Requests from use control the content |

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

## Phase 3: Declare

### Terraform provider and HCL configuration

You can write the configuration of Arvid in files, keep the files in Git, and apply them again on a different computer.

The content follows requests from use. When a user needs a resource or a field, the user requests it, and it goes into `BACKLOG.md`. Do not design the full schema before there is a request.

Dependencies: Arvid API.

## Later

[AIP 0001](docs/explanation/aip/0001-cloud-for-kind-on-one-laptop.md) lists possible later intents, such as BGP, KServe, a service mesh, and disks that stay after you delete a cluster. Each one needs its own AIP before it goes into this file.
