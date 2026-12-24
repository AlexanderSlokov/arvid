## Documentation flow

Follow this sequence for all documentation changes in Arvid:

1. `ROADMAP.md`: Add each new capability here first. Assign a phase and a target version to each capability. Move items from `ROADMAP.md` to `BACKLOG.md`, except corrections to existing artifacts such as a wrong figure or a stale path.
2. `BACKLOG.md`: Break each roadmap item into tasks here. Write the full descriptive title of each task. Do not use task ID codes such as `W5` or `X4`. List the files that each task modifies, its dependencies on other tasks, and an explicit "done when" condition. Group tasks by the artifact that they modify. Link the GitHub issue if one exists. The GitHub issue holds the discussion, and the backlog item holds the plan of record.
3. `CHANGELOG.md`: When a backlog task is complete, remove it from `BACKLOG.md`. Describe the result under `[Unreleased]` in `CHANGELOG.md`. Follow the Keep a Changelog format. Write each entry for an operator because entries become release notes verbatim. State what changed and why it matters.

## Documentation layout

Store documentation in `docs/` and follow the [Diátaxis](https://diataxis.fr/) convention:

- `docs/tutorials/`: Learning-oriented guides. A beginner follows steps to get a first result.
- `docs/how-to/`: Task-oriented guides. A competent user completes one specific goal.
- `docs/references/`: Information-oriented records. Store facts to look up, such as schemas, measured numbers, the paper, and session records. Keep these files descriptive and accurate.
- `docs/explanation/`: Understanding-oriented documents.

## Writing rules

1. Write every `*.md` file in ASD-STE100 (Simplified Technical English). Use ASD-STE100 as the single writing standard for all documentation. Focus on clear and accurate explanations.
2. Write all user-facing text in ASD-STE100. This rule applies to UI labels, empty states, verdicts, CLI output, and error messages.
3. Do not use task ID codes such as `W5` or `X4` in documentation or plans. Write the full task title instead.
4. Treat documentation like code. Write precise and maintainable text so you rewrite it less and readers understand faster.
5. Give each cluster in documentation and examples the name of a realm from Norse myth. Always give the first cluster the name `midgard`. Use names such as `asgard`, `vanaheim`, and `jotunheim` for more clusters.

## Arvid interfaces

- The Arvid API is the only path to read and change Arvid. Do not give the web console, the `arvid` command, or the Terraform provider a different path to the state.
- The web console can read and change the components of Arvid. Do not design it as a view only. A setting can make it read-only.
- When two clients change the same item, the last change applies. Do not add locks or merge logic.
- Add a new function to the API first. Then add it to the clients.
- Arvid manages clusters and the access to them. A cluster is a Kind cluster or a microVM cluster. Do not wrap the Kubernetes API of a cluster. Users manage workloads with Kubernetes tools, such as `kubectl` and Helm.
- Arvid trusts the user. Do not add confirmations, warnings, or extra steps before an action that opens a network path, such as the `lan` scope or a console that listens on all addresses. The Aurora rule that requires `hx-confirm` before an action that deletes data continues to apply.
- Kubernetes keeps the intent for each workload, such as the `arvid.internal/scope` annotation. Do not keep a second copy of this intent.

## MicroVM clusters

[AIP 0002](docs/explanation/aip/0002-clusters-in-microvms.md) gives the design and the reasons.

- Make microVMs only for clusters. Do not add functions for general virtual machines.
- A user can select the virtual network of a cluster. Do not add routers, subnets, or security groups that a user can configure.
- Supply load balancer addresses and disks from outside the cluster. Put software in the guest only when the work cannot occur outside, such as a mount.
- Give `/dev/kvm` only to runners. Give `NET_ADMIN` and `/dev/net/tun` only to runners and the network gateway. Do not use privileged mode.
- A change for microVM clusters must not change how Kind clusters operate.
- Do one step of the prototype sequence in AIP 0002 at a time. Record the evidence for its "Done when" condition before you start the next step.

## Web UI

Follow Naughtian's Aurora System (Edition 1: Lapis Lazuli):
- Reference: https://docs.naughtian.org/aurora/references/lapis-lazuli/
- Adoption guide: https://docs.naughtian.org/aurora/how-to/adopt-lapis-lazuli/

## Code style

- Keep each function between 4 and 20 lines. If a function is longer, split it.
- Keep each file under 500 lines. If a file is longer, split it by responsibility.
- Give each function one task and each module one responsibility (SRP).
- Use specific and unique names. Do not use generic names such as `data`, `handler`, or `Manager`. Use names that return fewer than 5 `grep` matches in the codebase.
- Write explicit types. Do not use `any`, `Dict`, or untyped functions.
- Do not duplicate code. Move shared logic into a separate function or module.
- Use early returns instead of nested `if` statements. Do not exceed 2 levels of indentation.
- Include the invalid value and the expected shape in every exception message.

## Comments

- Keep your comments when you refactor code. Comments record intent and provenance.
- Explain why the code exists, not what it does. For example, do not write `// increment counter` above `i++`.
- Write a docstring for each public function. Include the intent and one usage example.
- Add an issue number or commit SHA when a line exists because of a specific bug or upstream constraint.

## Tests

- Run all tests with a single command: `docker run --rm -v "$PWD:/src" -w /src golang:1.26-alpine go test ./...`. The CI also runs `gofmt -l .` and `go vet ./...`.
- Write a test for every new function. Write a regression test for every bug fix.
- Use named fake classes to mock external I/O (API, database, or filesystem). Do not use inline stubs.
- Make all tests F.I.R.S.T: fast, independent, repeatable, self-validating, and timely.

## Dependencies

- Inject dependencies through a constructor or a parameter. Do not use global state or direct imports for dependencies.
- Wrap third-party libraries behind a thin interface that this project owns.

## Structure

- Follow the convention of the framework (for example, Rails, Django, or Next.js).
- Use small, focused modules instead of large god files.
- Use predictable directory paths (for example, `controller/model/view` or `src/lib/test`).

## Formatting

- Use the default formatter of the language (for example, `cargo fmt`, `gofmt`, `prettier`, `black`, or `rubocop -A`). Do not discuss code style beyond the formatter output.

## Logging

- Use structured JSON for debug logs and observability logs.
- Use plain text only for user-facing CLI output.
