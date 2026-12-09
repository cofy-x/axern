import unittest
from unittest.mock import AsyncMock, Mock, patch

from axern.control.run.v1 import run_pb2
from axern_sdk import AsyncAxernClient, AxernClient
from axern_sdk.errors import SandboxLifecycleError


class SnapshotWaitTest(unittest.IsolatedAsyncioTestCase):
    async def test_waiters_close_their_watch_after_the_matching_update(self):
        pending = run_pb2.Run(
            version=7, status=run_pb2.RUN_STATUS_SUCCEEDED,
            rootfs_snapshot=run_pb2.RootfsSnapshotResult(status=run_pb2.ROOTFS_SNAPSHOT_STATUS_PENDING),
        )
        ready = run_pb2.Run(
            rootfs_snapshot=run_pb2.RootfsSnapshotResult(status=run_pb2.ROOTFS_SNAPSHOT_STATUS_READY),
        )
        running = run_pb2.Run(version=7, status=run_pb2.RUN_STATUS_RUNNING)
        for method, initial, update, result in (
            ("wait_rootfs_snapshot", pending, ready, ready.rootfs_snapshot),
            ("wait_run", running, pending, pending),
        ):
            with self.subTest(method=method):
                closed = Mock()

                def updates():
                    try:
                        yield update
                    finally:
                        closed()

                async def async_updates():
                    try:
                        yield update
                    finally:
                        closed()

                client = AxernClient.__new__(AxernClient)
                with patch.object(client, "get_run", return_value=initial), patch.object(
                    client, "watch_run", return_value=updates()
                ) as watch:
                    self.assertEqual(getattr(client, method)("run-1"), result)
                    watch.assert_called_once_with("run-1", after_version=7, timeout=None)
                    closed.assert_called_once()
                closed.reset_mock()
                async_client = AsyncAxernClient.__new__(AsyncAxernClient)
                with patch.object(async_client, "get_run", AsyncMock(return_value=initial)), patch.object(
                    async_client, "watch_run", Mock(return_value=async_updates())
                ) as watch:
                    self.assertEqual(await getattr(async_client, method)("run-1"), result)
                    watch.assert_called_once_with("run-1", after_version=7, timeout=None)
                    closed.assert_called_once()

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
