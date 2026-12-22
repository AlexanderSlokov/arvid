# Arvid

[![CI](https://github.com/AlexanderSlokov/arvid/actions/workflows/ci.yml/badge.svg)](https://github.com/AlexanderSlokov/arvid/actions/workflows/ci.yml)
[![License](https://img.shields.io/github/license/AlexanderSlokov/arvid)](LICENSE)

Arvid opens the load balancers of Kind clusters on your computer. You make a `LoadBalancer` Service or a Gateway, and Arvid opens its ports. You do not use `kubectl port-forward`.

Arvid runs as containers. It does not change the settings of your computer. [AIP 0001](docs/explanation/aip/0001-cloud-for-kind-on-one-laptop.md) gives the reasons for the design.

**Status:** Version 0.1.0. We tested it on Windows 11 with Docker Desktop and the WSL 2 backend. We did not test it on Ubuntu yet.

## Start Arvid

You need Docker, Kind, and `kubectl`.

1. Make a cluster. The first cluster also makes the `kind` Docker network, which Arvid needs.

   ```sh
   kind create cluster --name midgard
   ```

2. Start Arvid. Docker Compose downloads the image `ghcr.io/alexanderslokov/arvid`. To build the image from the source, add `--build`.

   ```sh
   docker compose up -d
   ```

3. Make a `LoadBalancer` Service, and then read its events.

   ```sh
   kubectl create deployment web --image=nginx:alpine
   kubectl expose deployment web --type=LoadBalancer --port=8088 --target-port=80
   kubectl describe service web
   ```

   The event `PortsOpen` shows the address, such as `127.0.0.1:8088/tcp`.

## Share one port between applications

Put HTTP applications behind one Gateway, and give each application a name that ends in `.localhost`. [examples/gateway.yaml](examples/gateway.yaml) is a Gateway for this purpose. [examples/vault](examples/vault) adds Vault to it, and the tutorial [Deploy Gitea with Helm](docs/tutorials/deploy-gitea-with-helm.md) adds Gitea.

If two load balancers want the same port, the oldest one keeps it. The other one gets a `PortsNotOpen` event.

## Permit access from the LAN

All ports are open only to the host by default. To open one Service or Gateway to the LAN:

1. Write the LAN address of the computer in a `.env` file, and start Arvid again.

   ```sh
   echo "ARVID_LAN_ADDRESS=192.168.1.10" > .env
   docker compose up -d
   ```

2. Add the annotation.

   ```sh
   kubectl annotate service web arvid.internal/scope=lan
   ```

We have not tested this function from a second device.

## Plans

Arvid will have an API, a web console that can read and change Arvid, and a Terraform provider. Refer to [ROADMAP.md](ROADMAP.md).

## Stop Arvid

Forwarder containers stay when Arvid stops. Remove them with the second command.

```sh
docker compose down
docker ps -aq --filter label=arvid.internal/target | xargs -r docker rm -f
```

## Run the tests

```sh
docker run --rm -v "$PWD:/src" -w /src golang:1.26-alpine go test ./...
```

## Contribute

Read [CONTRIBUTING.md](CONTRIBUTING.md). To report a security problem, read [SECURITY.md](SECURITY.md).

## License

Apache License 2.0. Refer to [LICENSE](LICENSE).
