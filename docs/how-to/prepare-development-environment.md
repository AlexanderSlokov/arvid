# Prepare the development environment

This guide tells you how to prepare a computer to develop and test Arvid. Run all commands from the root directory of this repository unless a step tells you differently.

## What you need

Select the tools for the part of Arvid that you change. You do not install Go on your computer, because all Go checks and builds run in a `golang:1.26-alpine` container.

| Work | Tools |
|---|---|
| Core Arvid and Kind clusters ([AIP 0001](../explanation/aip/0001-cloud-for-kind-on-one-laptop.md)) | Docker, [Kind](https://kind.sigs.k8s.io/), `kubectl`, [Helm](https://helm.sh/), and Git |
| Hoverboard virtual network lab ([lab/hoverboard](../../lab/hoverboard)) | Docker with `/dev/net/tun` |
| MicroVM clusters ([AIP 0002](../explanation/aip/0002-clusters-in-microvms.md)) | Linux with `/dev/kvm` (or Windows 11 with WSL 2 nested virtualization), Firecracker 1.16.1 or later, and `tcpdump` or Wireshark |
| Local build of the NixOS guest image | Nix with Flakes, and 30 GB or more of free disk space |

## Step 1: Verify the base tools and tests

1. Run the format check, `go vet`, and all unit tests for Arvid and the Hoverboard lab.

   ```sh
   docker run --rm -v "$PWD:/src" -w /src golang:1.26-alpine sh -c 'gofmt -l . && go vet ./... && go test ./... && cd lab/hoverboard && go vet ./... && go test ./...'
   ```

   On Windows PowerShell, write `${PWD}:/src` instead of `"$PWD:/src"`. The command must show no file names from `gofmt`, and all tests must pass.

2. Make a Kind cluster with the name `midgard`, and build Arvid from the source.

   ```sh
   kind create cluster --name midgard
   docker compose up -d --build
   docker compose ps
   ```

   Make sure that `guard`, `cloud-provider-kind`, and `exposer` run.

3. Stop Arvid and delete the test cluster when you finish this check.

   ```sh
   docker compose down
   kind delete cluster --name midgard
   ```

## Step 2: Configure WSL 2 on Windows 11

Skip this step on Ubuntu.

On a laptop with 16 GB of memory, WSL 2 gets approximately 7.6 GB by default. Two `k0s` microVM clusters (`midgard` and `asgard`), Docker, and a Nix image build need more memory and disk space, and Firecracker needs nested virtualization.

1. Make or edit `%USERPROFILE%\.wslconfig` on Windows:

   ```ini
   [wsl2]
   nestedVirtualization=true
   memory=12GB
   ```

   Adjust `memory` to fit your computer. Keep at least 4 GB for Windows. Make sure that the disk has 30 GB or more of free space for the Nix store and kernel build cache.

2. Restart WSL 2 from PowerShell, and then start Docker again.

   ```powershell
   wsl --shutdown
   ```

## Step 3: Check `/dev/kvm` in a container

Firecracker needs read and write access to `/dev/kvm` inside a container without privileged mode.

1. Run this check in Docker:

   ```sh
   docker run --rm --device /dev/kvm alpine sh -c 'ls -l /dev/kvm && test -r /dev/kvm -a -w /dev/kvm && echo "KVM is ready"'
   ```

   If the output shows `KVM is ready`, your Docker runtime can run microVM clusters.

2. If Docker Desktop on Windows cannot open `/dev/kvm`, prepare one of these alternatives for microVM work:
   - **Docker Engine in WSL 2:** Install Ubuntu 24.04 in WSL 2, install Docker Engine inside Ubuntu, turn off Docker Desktop integration for that distribution, and add your user to the `kvm` and `docker` groups (`sudo usermod -aG kvm,docker "$USER"`).
   - **Ubuntu Linux host:** Use an Ubuntu 24.04 computer or virtual machine that exposes `/dev/kvm`.

## Step 4: Run the Hoverboard network lab

The unit tests in step 1 test the switch and the gateway in memory. To run the full scenario with real TCP and Linux network namespaces, give the container `/dev/net/tun`, `NET_ADMIN`, and `SYS_ADMIN` (network namespaces need `SYS_ADMIN`; Arvid itself does not use `SYS_ADMIN`):

```sh
docker run --rm --cap-add SYS_ADMIN --cap-add NET_ADMIN --device /dev/net/tun -v "$PWD/lab/hoverboard:/src" -w /src golang:1.26-alpine go run .
```

Make sure that all five steps of the lab print results: address isolation between two networks, small flows on the gateway, direct routes for a 256 MiB transfer, route expiry after 2 seconds, and transfer without direct routes.

## Step 5: Prepare tools for the microVM prototype and guest image

1. **Firecracker:** Download Firecracker **v1.16.1 or later** from the [Firecracker releases page](https://github.com/firecracker-microvm/firecracker/releases) inside Ubuntu or WSL 2. Version 1.16.1 is the first version that supports Linux 6.18 guest kernels under the Firecracker kernel policy. If Nix is already installed, you can install Firecracker with Nix instead. The planned Arvid installer ([AIP 0003](../explanation/aip/0003-arvid-installer.md)) will automate this check, prefer Nix, and fall back to the direct download.

   ```sh
   firecracker --version
   ```

2. **Nix (only when you change the guest image):** Users of Arvid do not install Nix. If you build the NixOS root disk locally, install Nix in Ubuntu or WSL 2 with the Determinate Nix Installer. This installer turns on Flakes automatically, so you do not edit `nix.conf`:

   ```sh
   curl -fsSL https://install.determinate.systems/nix | sh -s -- install
   ```

3. **Multi-architecture image builds and GHCR:** Arvid publishes images for `linux/amd64` and `linux/arm64`. You do not need local ARM hardware:
   - GitHub Actions provides `ubuntu-24.04` (`amd64`) and `ubuntu-24.04-arm` (`arm64`) runners for public repositories.
   - Store the guest kernel (`vmlinux`) and read-only root disk (`rootfs.ext4`) as OCI artifacts in GitHub Container Registry (for example, `ghcr.io/alexanderslokov/arvid-guest:<k8s-version>`). Keep at least two Kubernetes minor versions in the registry so you can test cluster upgrades and rollbacks.

4. **Packet inspection:** Install `tcpdump` or Wireshark. Both tools decode Geneve frames ([RFC 8926](https://www.rfc-editor.org/rfc/rfc8926)) on UDP port `6081`, so you can inspect the VNI and control frames between runners and the network gateway.

## If a step fails

- **`gofmt -l .` prints all Go files on Windows:** Git checked out the files with `CRLF` line endings. Run `git config core.autocrlf input` and check out the files again with `LF` line endings.
- **`/dev/kvm` exists in WSL 2, but `test -r /dev/kvm -a -w /dev/kvm` fails on Ubuntu:** Check the permissions of `/dev/kvm` with `ls -l /dev/kvm`, add your user to the `kvm` group, and open a new shell session.
- **Out of memory during a Nix build or with two clusters:** Increase `memory` in `.wslconfig`, or stop one cluster before you start a local Nix build.
