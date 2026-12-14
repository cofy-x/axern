# Storage Architecture

Axern separates durable control state, optional managed Workspace data, Allocation-local writable files and bounded outputs. Workspace is an experimental retained-data resource; bounded output retention is not a general durable output-storage service.

The [managed Workspace profile](#managed-workspaces) uses XFS project quotas on the bound Node. [Cold backup and restore](#cold-backup-and-restore) describes the records and storage needed for recovery.

## Data Ownership And Lifetime

| Data | Owner and location | Lifetime |
| --- | --- | --- |
| Workload intent, declared-output specification, Allocations and their resource charges, placement, access grants, TunnelSessions, and Run result metadata | `controld` and PostgreSQL | Durable control state; contains no stdout or declared-output bytes |
| Managed Workspace identity, capacity and attachment generation | `controld` and PostgreSQL | Independent of Run/Allocation; retained charge ends only after confirmed explicit deletion |
| Workspace files and project quotas | `axnoded`, on its configured XFS filesystem | Retained across cleaned execution replacement; missing or replaced storage is unavailable |
| Writable sandbox rootfs and Allocation-local workspace | `axnoded` and node-local runtime filestore | One Allocation; no persistence promise across Allocation replacement or node loss |
| Sealed stdout/stderr and bounded declared outputs | `axnoded` node-local retention | Read-only through the Run output deadline; survives runtime cleanup and node-process restart, not node-disk loss |
| Published rootfs result | Operator-configured OCI repository; referenced by a derived Environment | Content-addressed and reusable across fresh Allocations; physical retention and unreferenced-blob GC are registry policy |
| Immutable rootfs, read-only image bundles, and image caches | `imagemgr` | Image-owned cache and live mount leases, separate from writable workload data |
| Runtime Secret file projections | `axnoded`, in private node-owned storage | One Allocation; separate from Workspace data, retained as a cleanup obligation until owned runtime resources are gone |
| Allocation ownership, cleanup intent, resource state, and recovery records | `axnoded` and its process-owned embedded database | Node-local recovery; not a second shared control-plane database |

PostgreSQL is the only authoritative central state backend. Unselected bytes disappear with Allocation cleanup. Selected declared outputs and bounded logs are sealed before runtime deletion and remain readable only until the immutable output deadline. An explicitly requested successful rootfs result is instead published as an immutable OCI image and referenced by a normal Environment. Downloaded outputs belong to the caller or an upper-layer system. Object storage is never authoritative execution state or a writable POSIX working directory for an Allocation, and Axern does not define a generic public Artifact or Snapshot root.

Runtime Secret projections are not Workspace files or image inputs. The node verifies private directory ownership, permissions and exact file/directory identity before preparing them; unsafe or mismatched storage fails closed. It does not adopt guest-created paths or overwrite an existing projection to recover authority. Projection cleanup follows the Allocation's runtime cleanup barrier, and an unresolved deletion retains its cleanup obligation. Execution metadata contains Secret references rather than private storage paths or values.

## Managed Workspaces

### Provisioning and capacity

The control plane records the Workspace ID, Namespace, bound Node, capacity charge, and provisioning intent in one transaction. The node provisions a private directory with an XFS project ID, inherited project assignment, and finite block and inode limits. It verifies enforcement and records ownership outside the guest-writable directory before reporting availability. Provisioning and deletion retry against the same identity.

PostgreSQL retains the charge during provisioning, attachment, detachment, unavailability, and deletion. This charge is independent of the Allocation's ephemeral rootfs. Quota limits do not reserve physical blocks. Operators must also account for image caches, filesystem overhead, and other host writes. Outstanding data obligations block Namespace deletion and Node retirement.

### Admission and writer release

A Run can attach one Workspace at `/workspace` on its bound Node. Admission locks the Namespace, Node, and Workspace, rechecks authorization and availability, and records the writer generation with the Run, Allocation, and create intent. The server must accept the required Workspace operation. A client cannot silently retry it as an ephemeral Run.

Before allowing writes, the node verifies the owner record, filesystem, directory, project quota, and attachment generation. The bind uses shared cache coherence. Overlapping mounts, arbitrary host paths, and concurrent attachments are rejected. A missing or mismatched retained directory makes the data unavailable. Attach and recovery never create an empty replacement.

Cancelling a Run retains the data. Writer release requires confirmed runtime, Sentry/Gofer, and mount cleanup, a matching durable generation receipt, and Allocation `RELEASED`. A terminal Run, an expired lease, a timeout, or revoked user access cannot transfer ownership. Delayed requests cannot affect a newer generation. SDK readiness waiters check for `READY` and an empty attachment without reserving it.

A daemon restart can recover a live runtime on the same boot only with matching identity, storage enforcement, and execution authority. A reboot ends the processes. After the old attachment is released, a fresh Run can reuse the files. Access handles remain bound to the old Allocation. A Run with a Workspace can declare bounded outputs but cannot publish its rootfs.

### Deletion

Delete rejects an active or unresolved attachment and records durable deletion intent. The node uses verified directory descriptors to remove only the owned tree. It rejects substituted symlinks and unexpected mounts. Capacity and project IDs remain committed until cleanup is confirmed, including when the disk is unavailable. Node revocation alone provides no evidence of data removal.

## Allocation-Local Filesystems

`axnoded` resolves an immutable image rootfs, prepares the allocation-private writable view, and tracks runtime, image, and workspace ownership. Read-only image mounts and runtime-owned bind mounts use the same target validation, conflict checks, and Allocation cleanup boundary.

Writable rootfs storage still requires node-local Allocation charge and runsc hard enforcement. The charged scope is the runsc file-backed root overlay, including metadata, copy-up, and whiteouts; image caches, logs, and process output streams do not silently become part of that charge. See [Resource Model](resource-model.md) and the [node rootfs storage contract](../../runtime/axnoded/docs/rootfs-storage.md).

A replacement Allocation starts from immutable image inputs and a fresh writable rootfs. An explicitly selected Workspace supplies retained files at `/workspace`; otherwise no writable directory is inherited. Process restart may recover an existing Allocation when its runtime and ownership records remain intact; this does not preserve Allocation-local files after node loss or Allocation replacement. Declare bounded file or tar outputs before Run admission when a recovering caller must download them after termination; export them to caller-owned durable storage before expiry. The limits and ownership rules are defined in the [Stable Domain Model](../product/domain-model.md).

## Recovery And Cleanup

Allocation ownership, globally unique identities, idempotent lifecycle operations, execution leases, and exact-ID fencing remain required. The node treats an expired ExecutionLease as durable fail-closed termination intent and actively stops the sandbox; expiry alone is not evidence that cleanup has already completed.

Node cleanup quiesces the workload, captures declared outputs, syncs object bytes and the manifest, and atomically publishes the sealed output before deleting the runtime. For an explicitly requested successful rootfs result, cleanup then streams the stopped workload's runsc writable upper layer while the supervising sandbox still exists. Imagemgr validates paths and special files, converts gVisor whiteouts and opaque-directory metadata to OCI layer entries, enforces the bounded size, appends the layer to the immutable base, publishes a digest reference, and persists a minimal receipt before runtime deletion. A partial imagemgr staging file is never authoritative and is removed before retry or recovery. Mount cleanup and writable Allocation-charge release happen only after required barriers and must complete before the associated resource commitment is released. Failed cleanup retains its ownership and retry state; it must not advertise still-owned capacity as free. Node restart preserves a terminal runtime while rootfs sealing is pending and reconciles these records against runtime inventory.

Controld derives every rootfs-sealing command from the frozen Run and Environment specifications. The node requires an exact match with its immutable Allocation recovery copy and rejects missing, conflicting, or non-terminal state. After OCI publication, the node receipt makes Delete retry idempotent across crashes. Controld commits the derived Environment, immutable image metadata, Run snapshot result, and Allocation release in one transaction, then acknowledges the receipt. ExecutionLease expiry only stops the workload; it does not delete the runtime or bypass either sealing barrier.

The final control-plane delete carries a presence-bearing output-sealing command built only from the persisted Run specification and its immutable retention deadline. It is an ephemeral command, not another output authority. When node recovery state exists, its declared-output copy must match the command exactly; when that state is unexpectedly absent, the node publishes explicit `node_unavailable` entries instead of an empty success manifest. The sealed manifest stores only a deterministic contract digest so retries cannot change paths, formats, media types, ordering, or the explicit zero-output contract. That digest is an integrity check, never an Allocation identity.

## Cold backup and restore

For a native installation, stop admission, drain executions and pending storage operations, and confirm that no writer remains. Follow the [native installation guide](../../deploy/standalone/INSTALL.md#protect-cold-backup-keys-and-credentials) to preserve a consistent set from the stopped installation.

| Part | Required evidence |
| --- | --- |
| Control state | PostgreSQL identities, authorizations, retained charges, writer generations, Run and Allocation records |
| Data filesystem | Workspace bytes, directory identities, project assignments, quota limits, and filesystem identity |
| Node state | Ownership markers and recovery records matching the control state and filesystem |
| Installation | Archive and schema versions, configuration, service identities, protected keys, and administrator recovery material |
| Execution inputs | Immutable image digests and continued access to the corresponding registry contents |

A database dump paired with a live directory copy can capture different generations. A development reset, cache rebuild, or archive swap cannot restore retained data. Use only the [qualified archive transitions](../../deploy/standalone/INSTALL.md#qualify-an-experimental-archive-transition) for upgrades.

For the [experimental replacement-Node procedure](../../deploy/standalone/INSTALL.md#qualify-a-replacement-node), fence the original installation and restore the stopped disk images in isolation using the same archive. Verify XFS identity, retained directories, and effective quotas. The replacement receives a fresh Node ID and credentials. The restore transaction revokes the original Node and commits the verified storage mappings before admission resumes. Workspaces keep their IDs and generations. Missing data, conflicting identity, or an unresolved writer blocks recovery. Verify access from a fresh Run and confirm that the old Allocation has no access.

## Validation

For managed Workspaces, test competing writers, delayed requests, partial cleanup, restart, reboot, quota exhaustion, unavailable storage, and deletion with an active attachment. After release or isolated restore, verify the retained files from a fresh Allocation and check that the previous Allocation has lost access.

Host checks cover ownership, accounting, inventory, and configuration. Linux checks exercise `runsc` enforcement, mounts, recovery, file transfer, and cleanup. Use the [verification tiers](../verification/local-full-verification.md) and [node verification matrix](../../runtime/axnoded/docs/verification.md) to select the required checks.
