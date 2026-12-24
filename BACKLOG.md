# Backlog

This file is the plan of record for open tasks. [AIP 0001](docs/explanation/aip/0001-cloud-for-kind-on-one-laptop.md) and [AIP 0002](docs/explanation/aip/0002-clusters-in-microvms.md) give the reasons for the design, and [README.md](README.md) tells you how to start Arvid and run the tests.

## Exposer

### Share ports 80 and 443 between Gateways by host name

**Status:** Open. Target version 0.1.1. No GitHub issue.

**Problem**

One forwarder container owns each host port. When two load balancers want port 80, the oldest one gets it, and the other one gets a `PortsNotOpen` event.

This occurs frequently. cloud-provider-kind makes its own Gateway, `kind-ingress-gateway`, for an Ingress. That Gateway and a Gateway of the user both want port 80. Many Helm charts use an Ingress.

**How to see the problem**

1. Start Arvid and apply a Gateway on port 80. The manifest in `examples/gateway.yaml` is an example.
2. Make an Ingress for a different application, with the host name `web.localhost`.
3. Run `kubectl get events -A | grep Ports`. The event for `kind-ingress-gateway` says that port 80 is in use.
4. Open `http://web.localhost`. The reply is 404, because the request goes to the wrong Gateway.

**Proposed design**

Use one shared router container for each host address. The router selects the Gateway by host name. Gateways continue to do all other routing.

- **Port 80:** Read the `Host` header of each request. One connection can contain requests for different hosts, so do not read only the first request. Go has `httputil.ReverseProxy` for this.
- **Port 443:** Read the server name (SNI) from the TLS handshake, and forward the connection without decryption. The Gateway keeps the certificate.
- **Host names:** Read them from `HTTPRoute.spec.hostnames`, `TLSRoute.spec.hostnames`, and the `hostname` of each Gateway listener. Use `parentRefs` to find the Gateway of a route.
- **Other ports:** Keep the current forwarders and the current conflict rule.

**Points to examine before you write code**

- Does cloud-provider-kind make an `HTTPRoute` for each Ingress? We saw the Gateway, but we did not examine the routes.
- A forwarder gets its configuration from command arguments, so a change needs a new container. For the router, this would stop the connections of all applications when one route changes. The router needs a different method to get new routes.
- An exact name must have priority over a wildcard such as `*.localhost`. If two Gateways use the same name, the oldest one keeps it and the other one gets an event.
- What occurs with a Gateway that has no host name? One such Gateway can be the default. A second one is a conflict.
- `removeDuplicateGateways` in `internal/expose/plan.go` keeps the Service and drops the Gateway when both have the same address. Controllers such as Envoy Gateway cause this. The router must still find the host names of the Gateway.
- A router for the `host` scope and a router for the `lan` scope must stay separate. A LAN client must not get an application with the `host` scope, also when it sends the host name of that application.

**Files**

- `internal/cluster/gateways.go`: read listener host names and routes.
- `internal/expose/target.go` and `internal/expose/plan.go`: add host names, and change the conflict rule for ports 80 and 443.
- `internal/expose/containers.go` and `internal/expose/reconcile.go`: start and update the router.
- `internal/route/` (new): select the upstream by `Host` header and by SNI.
- `cmd/arvid/main.go` and `cmd/arvid/commands.go`: add the router command.
- `README.md` and AIP 0001: change the text about port conflicts.

**Dependencies:** None.

**Done when**

- An Ingress and a Gateway, both on port 80, answer on the host at the same time with different names.
- Two Gateways on port 443 with different certificates each show the correct certificate.
- A WebSocket connection operates through port 80.
- A change to one route does not close the connections of other applications.
- Two Gateways with the same host name cause a `PortsNotOpen` event on the newer one.
- A test shows that the `lan` router does not send traffic to an application with the `host` scope.
- All ports that Docker publishes stay on `127.0.0.1`, unless the scope is `lan`.

## References (MicroVM prototype)

### Verify KVM access in containers on Ubuntu and Windows

**Status:** Open. Target version 0.3.0. No GitHub issue.

**Problem**

Firecracker needs `/dev/kvm` in each runner container without privileged mode. We did not test whether a container in Docker Desktop on Windows 11 (WSL 2 backend) or in Docker Engine inside WSL 2 can open `/dev/kvm`.

This is step 1 of the prototype sequence in [AIP 0002](docs/explanation/aip/0002-clusters-in-microvms.md). By the rule in [AGENTS.md](AGENTS.md), do one step of the prototype sequence at a time, and record the evidence for its "Done when" condition before the next prototype step goes into this file. This step does not change the code of Arvid.

**Files**

- `docs/references/kvm-in-containers.md` (new): record the host versions, commands, and test results.
- `docs/explanation/aip/0002-clusters-in-microvms.md`: link the recorded result from research question 1.

**Dependencies:** None.

**Done when**

- A container without privileged mode opens `/dev/kvm` for reading and writing on Ubuntu, and the command and software versions are recorded in `docs/references/kvm-in-containers.md`.
- The same command runs on Windows 11 with Docker Desktop (WSL 2 backend) and with Docker Engine in WSL 2, and both results are recorded in `docs/references/kvm-in-containers.md`.
- Research question 1 in AIP 0002 links to `docs/references/kvm-in-containers.md`.

