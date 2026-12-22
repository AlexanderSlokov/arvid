# Changelog

All notable changes to Arvid are in this file. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Added

- Arvid opens the ports of each `LoadBalancer` Service and Gateway of your Kind clusters on the host. You do not use `kubectl port-forward`. Start it with `docker compose up -d --build`.
- The `arvid.internal/scope=lan` annotation opens a Service or a Gateway to the LAN. Set `ARVID_LAN_ADDRESS` first.
- Arvid writes a `PortsOpen` or `PortsNotOpen` event on each Service and Gateway, so `kubectl describe` shows the address or the problem.

### Security

- cloud-provider-kind 0.12.0 publishes each load balancer and its Envoy admin port on `0.0.0.0`. The Arvid guard changes these addresses to `127.0.0.1`, so that only the scope that you select opens a port to the LAN.

### Fixed

- Gateways answer again after cloud-provider-kind stops without its cleanup, for example when the computer or Docker stops. Before this fix, the Gateway proxy kept the old address of cloud-provider-kind and gave empty replies until you deleted it manually. Now Arvid deletes each Gateway proxy that is older than cloud-provider-kind, and cloud-provider-kind makes it again with the correct address. Refer to [kubernetes-sigs/cloud-provider-kind#309](https://github.com/kubernetes-sigs/cloud-provider-kind/issues/309).
