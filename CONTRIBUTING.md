# Contribute to Arvid

Thank you for your help. This file tells you how to send a change.

## Before you start

- For a large change, open an issue first. Then we can agree on the design before you write code.
- Read [ROADMAP.md](ROADMAP.md) and [BACKLOG.md](BACKLOG.md). They show the planned work.
- Read [AGENTS.md](AGENTS.md). It contains the rules for code, tests, and documentation. These rules apply to people and to AI agents.

## Important rules

- Write all documentation and all user-facing text in ASD-STE100 (Simplified Technical English).
- Add new capabilities to `ROADMAP.md` first, and then add tasks to `BACKLOG.md`. When a task is complete, remove it from `BACKLOG.md` and describe the result in `CHANGELOG.md` under `[Unreleased]`.
- Write a test for each new function, and a regression test for each bug fix.
- Arvid runs as containers. Do not add a step that changes the settings of the host computer.

## Build and test

You need Docker. You do not need Go on your computer. For the full setup — including Windows 11 with WSL 2, `/dev/kvm` checks for microVM clusters, the Hoverboard network lab, and Nix guest image builds — read [Prepare the development environment](docs/how-to/prepare-development-environment.md).

```sh
docker run --rm -v "$PWD:/src" -w /src golang:1.26-alpine sh -c 'gofmt -l . && go vet ./... && go test ./...'
docker compose up -d --build
```

The first command must show no file names from `gofmt`. The CI runs the same checks on each pull request.

## Send a pull request

1. Fork the repository, and make a branch from `main`.
2. Make your change, and run the tests.
3. Open a pull request. Tell what the change does and why it is necessary.

## License

You send your contribution under the Apache License 2.0, as section 5 of the [LICENSE](LICENSE) tells.
