import unittest
from unittest.mock import AsyncMock, Mock, patch

from axern.control.run.v1 import run_pb2
from axern_sdk import AsyncAxernClient, AxernClient
from axern_sdk.errors import SandboxLifecycleError


class SnapshotWaitTest(unittest.IsolatedAsyncioTestCase):
    async def test_terminal_run_continues_watching_pending_snapshot(self):
        pending = run_pb2.Run(
            version=7, status=run_pb2.RUN_STATUS_SUCCEEDED,
            rootfs_snapshot=run_pb2.RootfsSnapshotResult(status=run_pb2.ROOTFS_SNAPSHOT_STATUS_PENDING),
        )
        ready = run_pb2.Run(
            rootfs_snapshot=run_pb2.RootfsSnapshotResult(status=run_pb2.ROOTFS_SNAPSHOT_STATUS_READY),
        )
        client = AxernClient.__new__(AxernClient)
        with patch.object(client, "get_run", return_value=pending), patch.object(
            client, "watch_run", return_value=iter([ready])
        ) as watch:
            self.assertEqual(client.wait_rootfs_snapshot("run-1"), ready.rootfs_snapshot)
            watch.assert_called_once_with("run-1", after_version=7, timeout=None)

        async def updates():
            yield ready

        async_client = AsyncAxernClient.__new__(AsyncAxernClient)
        with patch.object(async_client, "get_run", AsyncMock(return_value=pending)), patch.object(
            async_client, "watch_run", Mock(return_value=updates())
        ) as watch:
            self.assertEqual(await async_client.wait_rootfs_snapshot("run-1"), ready.rootfs_snapshot)
            watch.assert_called_once_with("run-1", after_version=7, timeout=None)

    async def test_missing_and_failed_snapshots_report_the_run(self):
        failed = run_pb2.Run(rootfs_snapshot=run_pb2.RootfsSnapshotResult(
            status=run_pb2.ROOTFS_SNAPSHOT_STATUS_FAILED, message="commit failed",
        ))
        for run, message in [
            (run_pb2.Run(), "run run-1 did not request a rootfs snapshot"),
            (failed, "run run-1 rootfs snapshot failed: commit failed"),
        ]:
            client = AxernClient.__new__(AxernClient)
            with patch.object(client, "get_run", return_value=run), self.assertRaisesRegex(
                SandboxLifecycleError, message
            ):
                client.wait_rootfs_snapshot("run-1")
            async_client = AsyncAxernClient.__new__(AsyncAxernClient)
            with patch.object(async_client, "get_run", AsyncMock(return_value=run)), self.assertRaisesRegex(
                SandboxLifecycleError, message
            ):
                await async_client.wait_rootfs_snapshot("run-1")
