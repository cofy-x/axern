"""Workspace provisioning requests and writer readiness observations."""

from axern.control.workspace.v1 import workspace_pb2
from axern_sdk.errors import SandboxLifecycleError


def create_workspace_request(
    *,
    node_id: str,
    capacity_bytes: int,
    inode_limit: int,
    namespace: str,
    labels: dict[str, str] | None,
) -> workspace_pb2.CreateWorkspaceRequest:
    if not node_id or any(
        type(value) is not int or value <= 0 or value >= 2**63
        for value in (capacity_bytes, inode_limit)
    ):
        raise ValueError(
            "node_id and positive int64 capacity_bytes/inode_limit are required"
        )
    if capacity_bytes % 512:
        raise ValueError("capacity_bytes must be 512-byte aligned")
    return workspace_pb2.CreateWorkspaceRequest(
        namespace=namespace,
        node_id=node_id,
        capacity_bytes=capacity_bytes,
        inode_limit=inode_limit,
        labels=dict(labels or {}),
    )


def workspace_is_ready(workspace_id: str, workspace: workspace_pb2.Workspace) -> bool:
    if workspace.id != workspace_id:
        raise SandboxLifecycleError("workspace readiness returned a different identity")
    if workspace.status == workspace_pb2.WORKSPACE_STATUS_READY:
        return not workspace.attached_allocation_id
    if workspace.status == workspace_pb2.WORKSPACE_STATUS_PROVISIONING:
        return False
    raise SandboxLifecycleError(f"workspace {workspace_id} is unavailable: {workspace.message}")
