# SDK User Model

This document defines the stable user-facing boundary shared by Axern SDKs and examples. Object identity, persistence, and ownership follow the [Stable Domain Model](domain-model.md).

An experimental [single-writer Workspace](../decisions/single-writer-workspaces.md) retains files on its bound Node. Callers recover live access with the original Allocation ID or retrieve available sealed output using a persisted Run ID. Starting a fresh Run with a retained Workspace gives it a new execution identity.

## Principles

- Keep the first runnable example short.
- Expose Axern concepts through the small product vocabulary of `Environment`, `Run`, `Sandbox`, and `Tunnel`.
- Treat `Environment -> Run -> Allocation` as the only durable execution model. `Sandbox` owns SDK ergonomics and cleanup around that chain; it is not a separately persisted resource or a hidden Service.
- Preserve the platform ownership model. SDK helpers should compile to public control-plane APIs instead of bypassing control-plane admission or node-local execution ownership.
- Keep low-level clients available for advanced workflows, but make the happy path obvious.

## Sandbox Files And Outputs

Sandbox rootfs writes, retained stdout/stderr and bounded declared outputs belong to one Allocation. An explicitly attached Workspace retains its mounted working directory across fresh Runs. A caller can declare up to 16 regular-file or directory-as-tar paths in the immutable Run specification. The node quiesces the Allocation and atomically publishes their manifest before deleting the runtime. Run stdout/stderr and declared outputs remain readable for 15 minutes from cleanup initiation, subject to node-disk availability. An upper-layer system owns durable publication of downloaded bytes.

```python
from axern_sdk import AxernClient, Sandbox

client = AxernClient.from_env()

with Sandbox(client=client, image="python:3.12-slim") as sandbox:
    sandbox.write_text("/tmp/result.txt", "hello from axern\n")
    sandbox.download_file("/tmp/result.txt", "result.txt", overwrite=False)
```

For crash recovery between process completion and client download, declare the path at Run creation and retrieve it later by persisted `run_id`. Full SDK downloads verify the manifest size and SHA-256 digest. The downloaded file belongs to the caller's filesystem; it is not an automatic object-store upload or a persistence guarantee for the Sandbox directory. Immutable image inputs and Allocation-local writable workspaces remain separate runtime concerns. See the [storage lifetime contract](../architecture/storage-architecture.md).

## Reusable Rootfs Results

Callers that need multiple fresh Allocations from one successfully prepared filesystem can set `rootfs_snapshot` when creating a Run and wait for its separate snapshot result. On success, the result contains a new Environment ID backed by a content-addressed OCI image. Every later Run from that Environment receives its own copy-on-write Allocation. This is a direct Run option rather than a Sandbox option: `Sandbox.close()` cancels its long-lived Run, while rootfs sealing requires a successful primary workload exit.

The snapshot contains the writable rootfs changes only. Allocation bind mounts, image mounts, Secret projections, kernel filesystems, active processes, sockets, sessions, and declared-output retention are not copied. Snapshot creation is bounded by the Run's ephemeral-storage limit and a 32 GiB platform ceiling. A cancelled or failed Run never produces an Environment, and a missing node recovery record produces an explicit failed result rather than an empty image.

## Connections

SDK constructors require explicit endpoint and TLS configuration. Environment and context loading are explicit factories:

```python
from axern_sdk import AxernClient

client = AxernClient.from_env()
hk = AxernClient.from_context("~/.config/axern/config.json", "hk")
```

`from_env()` reads:

- `AXERN_ENDPOINT`, defaulting to the public gateway API endpoint (`127.0.0.1:25000` in local dev)
- `AXERN_TLS_CA_CERT`
- `AXERN_TLS_CERT`
- `AXERN_TLS_KEY`

`from_context()` reads the same versioned context schema used by the CLI. SDK constructors never inspect the user directory implicitly.

## Common Contract

The Go, Python, and TypeScript SDKs consume the same versioned fixtures under `sdk/contracts/v1` for context and proxy behavior, resource quantities, sandbox sources, lifecycle operations, files, processes, archives, tunnels, and public error classification. Run `make sdk-contract-verify` before an SDK release.

The [shared Run status cases](../../sdk/contracts/v1/run_states.json) classify workload completion for wait and Sandbox startup. A terminal Run with a pending rootfs snapshot can still publish a snapshot update.

Tunnel event history is returned in descending event ID order. For each peer, the most recent connect or disconnect event in that history determines its observed state. Sandbox startup waits for a current client connection. The [shared Tunnel histories](../../sdk/contracts/v1/tunnel_peer_events.json) cover disconnection and reconnection within the same session.

The [shared cleanup scenarios](../../sdk/contracts/v1/sandbox_cleanup.json) specify the cleanup RPCs after interrupted readiness, partial failure, retry and a borrowed Environment or Workspace. Closing a Sandbox retires its active Allocation handle and stops local Tunnel forwarding and renewal scheduling. The SDK keeps the IDs of its own Run, Environment and acknowledged Tunnel sessions until the corresponding cleanup RPC succeeds or confirms absence. This includes a Tunnel whose peer failed to connect after session creation. If cleanup fails, close the same Sandbox again to retry the outstanding operations. A new start on that handle is rejected while cleanup is pending. An explicitly supplied Environment and a retained Workspace remain caller-owned.

Public RPC errors preserve the operation, RPC code, server details, retryability, and allocation identity when one exists. Validation, not found, permission, timeout, cancellation, and unavailable failures remain distinct. SDKs do not retry mutating RPCs. Idempotent reads and Run-watch reconnects may retry only within the caller's total deadline.
