<p align="center">
  <img src="./assets/readme/hero.svg" width="100%" alt="Axern — self-hosted execution for AI agents: Environment → Run → Allocation → runsc sandbox">
</p>

<p align="center">
  <a href="https://github.com/cofy-x/axern/actions/workflows/ci.yml"><img src="https://github.com/cofy-x/axern/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="./LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue.svg" alt="License: Apache-2.0"></a>
</p>

<p align="center">
  <a href="https://axern.cofy-x.space">Documentation</a> ·
  <a href="https://axern.cofy-x.space/getting-started/">Quickstart</a> ·
  <a href="https://axern.cofy-x.space/sdk/">SDKs</a> ·
  <a href="./README.zh-CN.md">简体中文</a>
</p>

Axern is an open-source platform for running isolated tasks on your own infrastructure. Use the CLI or the Go, Python, and TypeScript SDKs to start a Run, inspect its processes and files, and retrieve results. Linux nodes use gVisor (`runsc`) for isolation.

> **Project status:** Axern is pre-1.0. The [native preview](./deploy/standalone/INSTALL.md#published-native-previews) packages the CLI, services, gVisor and systemd installer for Ubuntu 24.04. Persistent Workspaces require dedicated XFS storage with project quotas. The [cold upgrade procedure](./deploy/standalone/INSTALL.md#qualify-an-experimental-archive-transition) lists the qualified amd64 preview pair. Operators can also [restore a drained installation on a replacement host](./deploy/standalone/INSTALL.md#qualify-a-replacement-node) after fencing the original. Docker Compose serves local development. Allocation-local files follow the execution lifetime, and sealed outputs expire 15 minutes after cleanup begins.

## Execution and files

An [Environment](./docs/product/domain-model.md#environment) specifies the input for a Run. Each Run gets a unique Allocation. The SDK's Sandbox gives you access to that execution. Starting a new Run creates a new Allocation, even if it uses the same files.

| What you need | How Axern handles it |
| --- | --- |
| Common tools or read-only inputs | Use an OCI image or an additional read-only image mount. |
| Files for one execution | Write to the Allocation's private filesystem. Declare outputs before starting and download them before expiry. |
| Editable files across Runs | Attach an experimental [Workspace](./docs/architecture/storage-architecture.md#managed-workspaces) on its bound Node. A new writer must wait for the previous attachment to be released. |

[Agent workload images](./images/agents/README.md) share a base and development toolchain, then add official Claude Code or Codex programs in separate layers. Build them locally with `make agent-images`; model credentials, provider selection, tasks and session policy remain runtime inputs owned by the caller.

<p align="center">
  <img src="./apps/docs/public/terminal/axern.svg" width="760" alt="Current axern CLI command groups: server, development, Workspaces and execution">
</p>

## Quickstart

For Linux single-host serving, download, verify and stage the native preview using the [installation guide](./deploy/standalone/INSTALL.md). Operate the installed server with `axern server start`, `status`, `logs` and `stop`. API contexts select remote execution services; they do not change the host managed by `server`.

Use the CLI, services and SDKs from one coordinated release or source revision. For repository development on Linux or a macOS Linux VM, use Go 1.27.4, Make and Docker Compose v2:

```bash
make quickstart-source
make axern-cli-build
./bin/axern context list
```

`quickstart-source` builds current service images and verifies the source Compose stack. The packaged Compose lifecycle is `axern dev up|status|logs|down`; it is separate from the installed server and retains the machine-local context/data identity. A published CLI's development bundle requires its matching published service images. See the [CLI contract](./apps/cli/README.md) for deployment commands and contexts.

[Workspace usage](./apps/docs/src/content/docs/guides/workspaces.md) covers retained files through fresh Runs. Without a Workspace, existing ephemeral execution stays available. Agent programs, tasks and session recovery remain caller-owned.

For repository development, run `make verify-changed` and the affected Linux checks locally before merging. Use `make verify-full` for broad changes and `make verify-release` for release candidates. Hosted CI and full regression are available on demand. See the [verification tiers](./docs/verification/local-full-verification.md).

## What You Can Build

- **Agent sandboxes:** execute agent-generated code behind a runsc isolation boundary while retaining process, file, terminal, and output APIs.
- **Concurrent agent tasks:** execute coding, research, evaluation, or data processing work through independent Runs, with explicit inputs, outputs, and lifecycle evidence.
- **SDK-driven execution:** use a released SDK to create Runs, operate their Allocations, seal bounded declared outputs, publish a successful writable rootfs as a reusable Environment, and recover by public resource identity.

## Architecture

```mermaid
flowchart LR
    Client["CLI and SDK clients"] --> Gateway["gatewayd\npublic control and data edge"]
    Gateway --> Control["controld\ndurable intent and placement"]
    Gateway --> Tunnel["tunneld\nreverse TCP relay"]
    Gateway --> Node["axnoded\nsandbox execution"]
    Control --> Node
    Node --> Egress["egressd\ntrusted egress policy enforcement"]
    Node --> Image["imagemgr\nOCI image mounts"]
    Node --> Runtime["runsc sandboxes"]
```

`gatewayd` is the unified external gateway for public control and Allocation-scoped data-plane traffic; `controld` and PostgreSQL remain authoritative for product state, while node services own host-local execution, images, networking, and Allocation-local writable storage. A Run can declare a bounded set of files or tar archives for node-local sealing before runtime cleanup; callers download and durably publish those bytes before the reported output expiry, which is 15 minutes after cleanup begins. A successful finite Run may separately publish its complete writable rootfs as a content-addressed OCI image and ordinary reusable Environment. Neither path creates a persistent workspace or generic object store. See the [storage architecture](./docs/architecture/storage-architecture.md), [runtime architecture](./docs/architecture/runtime-architecture.md), and [resource model](./docs/architecture/resource-model.md).

Public clients are available in Go, Python, and TypeScript under [`sdk/`](./sdk/README.md). Shared wire contracts are defined in [`sdk/proto`](./sdk/proto/README.md).

## Kubernetes Install

Follow the [Kubernetes installation guide](./apps/docs/src/content/docs/getting-started/kubernetes.md) to provision signing material, supply qualified node memory reserves, bind explicit Node identities, install the control plane, and admit nodes before waiting for runtime readiness. SSH is optional and uses Principal Credentials. Do not skip the identity and admission steps by running a bare Helm install.

Treat each Axern release as one coordinated CLI, SDK, chart, and runtime version. Review its [release notes](./docs/releases/) before upgrading and use artifacts only after publication completes; a source version is not proof of artifact availability. The command overview is generated from source CLI help; it is not a deployed workload or performance measurement.

## Deployment

- [Native Linux installation](./deploy/standalone/INSTALL.md) is the experimental single-host systemd path; [payload construction](./deploy/standalone/README.md) records its build and qualification boundaries.
- [Docker Compose and kind](./deploy/local/README.md) are the repository-owned local truth environments.
- The [Axern Helm chart](./deploy/helm/axern/README.md) is cloud-neutral and accepts operator-owned image registries, certificates, storage classes, and secrets.
- Provider account setup, cluster creation, credentials, and regional release automation intentionally live outside this repository.

Axern does not claim that a default local or example deployment is safe for an untrusted multi-tenant environment. Review authentication, TLS, network policy, runtime isolation, image trust, secret storage, resource limits, and persistent storage before production use. Report vulnerabilities according to [SECURITY.md](./SECURITY.md).

## Contributing

Contributions are welcome. Read [CONTRIBUTING.md](./CONTRIBUTING.md), follow the [Code of Conduct](./CODE_OF_CONDUCT.md), and sign every commit under the [Developer Certificate of Origin](./DCO). Project decisions follow the [governance model](./GOVERNANCE.md).

## License

Copyright 2026 cofy-x.

Licensed under the [Apache License, Version 2.0](./LICENSE).
