"""Run workload and rootfs snapshot completion rules."""

from axern.control.run.v1 import run_pb2
from axern_sdk.errors import SandboxLifecycleError


def run_is_terminal(run: run_pb2.Run) -> bool:
    return run.status in {
        run_pb2.RUN_STATUS_SUCCEEDED,
        run_pb2.RUN_STATUS_FAILED,
        run_pb2.RUN_STATUS_CANCELLED,
    }


def rootfs_snapshot_result(run_id: str, run: run_pb2.Run) -> run_pb2.RootfsSnapshotResult | None:
    if not run.HasField("rootfs_snapshot"):
        raise SandboxLifecycleError(f"run {run_id} did not request a rootfs snapshot")
    snapshot = run.rootfs_snapshot
    if snapshot.status == run_pb2.ROOTFS_SNAPSHOT_STATUS_READY:
        return snapshot
    if snapshot.status == run_pb2.ROOTFS_SNAPSHOT_STATUS_FAILED:
        raise SandboxLifecycleError(f"run {run_id} rootfs snapshot failed: {snapshot.message}")
    return None
