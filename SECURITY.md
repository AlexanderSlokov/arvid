# Security policy

## Supported versions

Only the latest release gets security fixes.

## Report a problem

Do not report a security problem in a public issue.

Use the private report function of GitHub:

1. Go to the [Security tab](https://github.com/AlexanderSlokov/arvid/security) of this repository.
2. Click **Report a vulnerability**.
3. Tell us the version of Arvid, your operating system, your Docker version, and the steps that show the problem.

We reply in 7 days or less.

## What is a security problem in Arvid

Arvid controls which ports Docker opens on your computer. These are examples of security problems:

- A port opens on an address that is not `127.0.0.1`, and the object does not have the `arvid.internal/scope=lan` annotation.
- A port opens on `0.0.0.0` or on all addresses.
- A request to the guard socket goes to Docker without the changes of the guard.
- A container of Arvid gets more access to the Docker API than this documentation tells.

These are not security problems in Arvid:

- A port opens on the LAN after you add the `lan` scope. Arvid trusts the user and does not ask for a confirmation.
- A problem in an application that you deploy in a Kind cluster.
- A problem in cloud-provider-kind, Kind, or Docker. Report it to that project. If Arvid must change because of it, also tell us.
