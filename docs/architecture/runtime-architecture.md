# Runtime Architecture

Object identity and ownership follow the [Stable Domain Model](../product/domain-model.md). This document describes the current component and traffic boundaries that implement it.

Axern separates durable product intent from node-local execution:

- `controld` and PostgreSQL own Environments, Runs, Allocations with their resource charges, allocation access grants, TunnelSessions, placement, authorization, and durable lifecycle state. Axnoded persists the locally received execution-lease deadline with its Allocation recovery record.
- `axnoded` owns node-local Allocation execution, recovery, cleanup, and allocation-scoped reporting. Its local state and queues cannot become a second source of product truth.
- `gatewayd` is the unified external gateway for public control and Allocation-scoped data-plane protocols. It owns no placement, lifecycle, or durable product state.
- `imagemgr`, `egressd`, `bpfnet`, and `tunneld` own narrow image, network, or relay responsibilities below the Run lifecycle.
- SDK `Sandbox` objects compose the durable `Environment -> Run -> Allocation` chain without creating another lifecycle.

[Imagemgr](../../runtime/imagemgr/README.md) manages OCI image extraction, immutable rootfs identity and read-only mount leases. Native, Compose and Kubernetes deployments use the same image path.

## External And Internal Flows

Public clients send Allocation identities to `gatewayd`, never node targets or private access tokens. Gatewayd forwards control RPCs to `controld`; for process, file, archive, terminal, and SSH operations it resolves the target and AllocationAccessGrant bound to that exact Allocation ID before forwarding to `axnoded`. The public request remains credential-free; gatewayd overwrites private access metadata on every backend attempt, and axnoded accepts exactly one non-empty value. Internal lifecycle and status paths remain direct.

| Flow | Path | Authority |
| --- | --- | --- |
| Public control API | Client -> `gatewayd` -> `controld` | `controld` and PostgreSQL |
| Process, file, archive, terminal, and SSH | Client -> `gatewayd` -> `axnoded` | Allocation and AllocationAccessGrant resolved by `controld`; execution owned by `axnoded` |
| Allocation lifecycle | `controld` -> `axnoded` | `controld` owns intent; `axnoded` owns node-local execution |
| Lifecycle and capability reporting | `axnoded` -> `controld` | Node observations originate at `axnoded`; Run result and Allocation convergence are committed by `controld` |
| Tunnel client peer | Client -> `gatewayd` -> `tunneld` | TunnelSession belongs to `controld`; relay pairing belongs to `tunneld` |
| Tunnel node peer | `axnoded` -> `tunneld` | Allocation-local binding belongs to `axnoded`; relay pairing belongs to `tunneld` |

```mermaid
flowchart LR
    CLI["axern CLI / SDK"] --> Gateway["gatewayd"]
    Gateway -->|public control RPCs| Ctrl["controld"]
    Ctrl --> DB["Postgres"]
    Node --> Snapshot["ordered atomic NodeSummary"]
    Snapshot --> Ctrl
    Ctrl -->|Allocation lifecycle| Node["axnoded lifecycle API"]
    Node --> CtrlStatus["BatchReportAllocationLifecycle"]
    CtrlStatus --> RunState["Run result + Allocation lifecycle"]
    Gateway -->|resolve target and access grant| Ctrl
    Gateway -->|Allocation-scoped operations| NodeExec["NodeSandbox with AllocationAccessGrant"]
    NodeExec --> Node
    Gateway -->|client peer| Tunnel["tunneld"]
    Node -->|node peer| Tunnel
```

## Runtime Invariants

- Linux nodes execute workloads using gVisor (`runsc`). The node rejects execution if it cannot verify required isolation, network policy, or platform capabilities. See [Observed Capability Providers](observed-capability-providers.md) and [Sandbox Network Policy](sandbox-network-policy.md).
- Lifecycle and exit observations use the globally unique, never-reused Allocation ID to update the owning Run.
- The writable rootfs is Allocation-local. An explicitly attached Workspace retains files across Runs and admits one writer after confirmed release of its previous attachment. See the [Storage Architecture](storage-architecture.md) for data lifetimes.
- Requests drive placement and resource charging, limits drive runtime enforcement, and node capacity remains typed evidence. See the [Resource Model](resource-model.md).
- The private lifecycle request remains typed from `controld` through `axnoded`: resolved secrets, registry credentials, ports, network mode, and egress policy are validated before request identity is computed. JSON side channels and behavior-bearing OCI labels are not execution contracts.

## Local DNS Ownership And Host Integration

The installed CLI owns the resolver snapshot applied by `axern dev up`. On native Linux it selects non-loopback nameserver addresses from `/etc/resolv.conf`, then `/run/systemd/resolve/resolv.conf` if the first file contains none. On Docker Desktop it leaves discovery to the Node container inside the VM. An explicit `AXERN_LOCAL_DNS_NAMESERVERS` list takes precedence on either platform. Axnoded validates the effective non-loopback upstreams, writes the Allocation's `/etc/resolv.conf`, and fails resolver-dependent operations when no usable upstream exists. It never invents a public resolver. `axern dev doctor` separately checks configuration, Node reachability and, with `--probe --image`, resolution through a real Run and runsc sandbox.

The resolver snapshot captures nameserver addresses at startup. The addresses alone cannot guarantee the same search domains or per-domain VPN routing as the host. The snapshot does not track later changes. Axern provides no DNS cache or DNSSEC validation. A configured override must be reachable from the Node and the sandbox. Check DNS-dependent workloads on the actual host and VM combination.

## Runtime Backend Boundary

Public requests identify the execution by Allocation ID. `axnoded` keeps container names, bundles, OCI state, and recovery checkpoints private. It uses `runsc` for creation, recovery, process and file transport, cleanup, and enforcement checks. The public API exposes no runtime selector.
