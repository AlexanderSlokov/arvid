# AIP 0003: An installer for Arvid

- **Status:** Accepted on 2026-12-24
- **Author:** Aleksandr Slokov
- **Created:** 2026-12-24
- **Related:** [AIP 0001](0001-cloud-for-kind-on-one-laptop.md) and [AIP 0002](0002-clusters-in-microvms.md)

## Summary

Arvid gets an installer. Before it starts or sets up Arvid, the installer checks the prerequisites for Firecracker on WSL 2 and Linux. When Firecracker is missing, the installer tries to install it with Nix first. If Nix is not available, the installer downloads and installs Firecracker directly.

## Context

[AIP 0001](0001-cloud-for-kind-on-one-laptop.md) states that Arvid operates in containers and does not depend on software or settings of the host operating system. That works well for Kind clusters because Docker Compose downloads the images and runs everything in containers.

[AIP 0002](0002-clusters-in-microvms.md) adds microVM clusters with Firecracker. Running Firecracker needs host prerequisites that Docker Compose cannot check or install by itself:

- Operating system support: Linux or Windows 11 with WSL 2.
- Nested virtualization on WSL 2 (`nestedVirtualization=true` in `.wslconfig`).
- Read and write access to `/dev/kvm`.
- A Firecracker binary (version 1.16.1 or later for Linux 6.18 guest kernels) when a user runs or develops the prototype steps outside a runner image.

Without an installer, each user must check these prerequisites and install Firecracker by hand.

## Decision

Arvid will provide an installer with this sequence:

1. **Check Firecracker prerequisites first.**
   - Detect the host environment: Linux or Windows with WSL 2.
   - Check that `/dev/kvm` exists and is readable and writable.
   - On WSL 2, check whether nested virtualization is enabled and report the required `.wslconfig` change if it is not.
   - Check whether a supported Firecracker binary (version 1.16.1 or later) is already installed.

2. **Install Firecracker with Nix first.**
   - If the `nix` command is available on the host, the installer calls Nix to install Firecracker.
   - This keeps Firecracker reproducible and uses the same tool that builds the NixOS guest image in [AIP 0002](0002-clusters-in-microvms.md).

3. **Fall back to a direct Firecracker download.**
   - If `nix` is not available, the installer downloads the official Firecracker release binary (version 1.16.1 or later) for the host architecture (`x86_64` or `aarch64`) and installs it.
   - Users do not have to install Nix only to get Firecracker.

4. **Continue with Arvid setup.**
   - After the prerequisite check and installation step complete, the installer reports what is ready (and what requires a restart, such as `wsl --shutdown` after a `.wslconfig` change).
   - If `/dev/kvm` is not available on the host, the installer reports that microVM clusters cannot operate on that host, and Kind clusters remain available.

## Decisions table

| Subject | Decision |
|---|---|
| Prerequisite order | Check Firecracker prerequisites on WSL 2 and Linux first |
| First install method | Call Nix when `nix` is available |
| Fallback install method | Download and install Firecracker directly when `nix` is missing |
| Host requirement for users | Nix is optional; users who only install Arvid do not need to install Nix |

## Changes to AIP 0001

| Text in AIP 0001 | Change |
|---|---|
| Arvid does not depend on software or settings of the host operating system | The Arvid runtime continues to operate in containers. The installer checks host prerequisites for Firecracker on WSL 2 and Linux and installs Firecracker when it is missing. |

## Consequences

- **Positive:** Users get a clear prerequisite check before they hit runtime failures with `/dev/kvm` or an old Firecracker version.
- **Positive:** Contributors and users who already have Nix get a Nix-managed Firecracker installation automatically.
- **Positive:** Users without Nix still get Firecracker without extra manual steps.
- **Trade-off:** Arvid now maintains an installer script or binary in addition to its container images, and must handle both Linux and WSL 2 environments.
- **Trade-off:** The direct-download fallback must pin a verified Firecracker version (1.16.1 or later) and match the host CPU architecture.

## Open questions

1. Should the installer be a subcommand of the `arvid` CLI (for example, `arvid install`), a standalone shell script, or both?
2. Which checksum or signature verification method will the direct-download fallback use for Firecracker releases?
3. Should the installer run Nix with `nix profile install` or another command on hosts that use Determinate Nix?
