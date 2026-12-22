# Changelog

All notable changes to Arvid are in this file. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

## [0.1.0] - 2026-12-22

The first release. We tested it on Windows 11 with Docker Desktop and the WSL 2 backend. We did not test it on Ubuntu, and we did not test access from a second device on the LAN.

Each host port has one owner. When an Ingress and a Gateway both want port 80, only the oldest one gets it. Version 0.1.1 will share ports 80 and 443 by host name.

### Added

- Arvid opens the ports of each `LoadBalancer` Service and Gateway of your Kind clusters on the host. You do not use `kubectl port-forward`. Start it with `docker compose up -d`.
- The image `ghcr.io/alexanderslokov/arvid` for `linux/amd64` and `linux/arm64`. Docker Compose downloads it, so you do not have to build Arvid.
- The `arvid.internal/scope=lan` annotation opens a Service or a Gateway to the LAN. Set `ARVID_LAN_ADDRESS` first.
- Arvid writes a `PortsOpen` or `PortsNotOpen` event on each Service and Gateway, so `kubectl describe` shows the address or the problem.
- Arvid repairs Gateways after cloud-provider-kind stops without its cleanup, for example when the computer or Docker stops. Without this repair, the Gateway proxy keeps the old address of cloud-provider-kind and gives empty replies. Arvid deletes each Gateway proxy that is older than cloud-provider-kind, and cloud-provider-kind makes it again with the correct address. Refer to [kubernetes-sigs/cloud-provider-kind#309](https://github.com/kubernetes-sigs/cloud-provider-kind/issues/309).
- The tutorial [Deploy Gitea with Helm](docs/tutorials/deploy-gitea-with-helm.md).

### Security

- cloud-provider-kind 0.12.0 publishes each load balancer and its Envoy admin port on `0.0.0.0`. The Arvid guard changes these addresses to `127.0.0.1`, so that only the scope that you select opens a port to the LAN.

[Unreleased]: https://github.com/AlexanderSlokov/arvid/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/AlexanderSlokov/arvid/releases/tag/v0.1.0
