# Axern Documentation Guide

Use these documents to check how this revision behaves. The [repository map](../.x/README.md) locates component owners, [Agent Contract](../AGENTS.md) covers development rules, and the [documentation site](../apps/docs/README.md) contains public guides in English and Simplified Chinese.

## Reading and maintaining the docs

| Question | Where to look |
| --- | --- |
| What does a public object represent? | [Domain model](product/domain-model.md) and [SDK user model](product/sdk-user-model.md) |
| Which component implements a behavior? | [Architecture](#architecture) and the owning module's README |
| How can I reproduce or check it? | [Verification](#verification) and [operations](#releases-and-operations) |
| What changed in a specific version? | [Release notes](releases/) |

Document observable behavior, supported configurations, and known limitations beside their implementation. Keep each contract in one place and link to it from related guides. When behavior changes, update the relevant examples, compatibility notes, and checks together. Keep proposals and historical rationale out of current operating instructions. Follow the [Markdown formatting rules](../.x/coding-standards.md#markdown-formatting).

## Architecture

| Document | Covers |
| --- | --- |
| [Runtime architecture](architecture/runtime-architecture.md) | Control plane and node runtime |
| [Observed capability providers](architecture/observed-capability-providers.md) | Node observations, admission, and enforcement |
| [Sandbox network policy](architecture/sandbox-network-policy.md) | Egress enforcement, DNS rules, and admission requirements |
| [Execution lifecycle](architecture/execution-lifecycle.md) | Run and Allocation transitions, access, and cleanup |
| [Resource model](architecture/resource-model.md) | Requests, limits, quotas, and diagnostics |
| [Authorization](architecture/authorization.md) | Principal identity, Namespace roles, gateway trust, and rotation |
| [Storage architecture](architecture/storage-architecture.md) | Allocation-local files, Workspaces, retained capacity, backup, restore, image mounts, and outputs |
| [Agent workload images](../images/agents/README.md) | Image layers, version locks, build commands, and runtime inputs |

For a module-internal design, prefer that module's `docs/` directory. Promote material here only when multiple modules need the same model.

## Verification

- [Verification tiers](verification/local-full-verification.md) lists checks for source changes, Linux behavior, full regression, and release candidates.
- [Dependency license policy](legal/dependency-licenses.md) describes the release inventory and license checks.

## Releases And Operations

- [Release notes](releases/) record changes, compatibility, and upgrade steps for each version.
- [Devbox workflow](operations/devbox.md) covers the Linux development stack, service restart, and debugging.
- [Release operations](operations/releases.md) covers versioning, publication, and fresh-cluster acceptance.
- [Runtime logs](operations/runtime-logs.md) maps symptoms to components and log paths.
- [Kubernetes Helm chart](../deploy/helm/axern/README.md) describes scheduling, storage, observability, and networking settings.
