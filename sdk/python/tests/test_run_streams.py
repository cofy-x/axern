import asyncio
from concurrent.futures import ThreadPoolExecutor
import unittest
from unittest.mock import AsyncMock, Mock, patch

import grpc
from axern.control.run.v1 import run_pb2, run_pb2_grpc
from axern.node.sandbox.v1 import node_pb2, node_pb2_grpc
from axern_sdk import AsyncAxernClient, AxernClient
from axern_sdk._internal.read_stream import ReadStreamRetry
from axern_sdk.errors import SandboxNotFoundError, SandboxTimeoutError


class ReadServer(run_pb2_grpc.RunControlServicer, node_pb2_grpc.NodeSandboxServicer):
    def __init__(self):
        self.versions = []
        self.cursors = []

    def GetRun(self, request, context):
        return run_pb2.GetRunResponse(run=run_pb2.Run(id=request.run_id, allocation_id="alloc-a"))

    def WatchRun(self, request, context):
        self.versions.append(request.after_version)
        yield run_pb2.WatchRunResponse(run=run_pb2.Run(version=8))
        if request.after_version == 7:
            context.abort(grpc.StatusCode.UNAVAILABLE, "watch interrupted")
        yield run_pb2.WatchRunResponse(run=run_pb2.Run(version=9))

    def ReadOutput(self, request, context):
        self.cursors.append((request.allocation_id, request.cursor))
        if len(self.cursors) == 1 or not request.follow:
            context.abort(grpc.StatusCode.NOT_FOUND, "output pending")
        if request.cursor == "":
            yield node_pb2.ReadOutputResponse(next_cursor="one")
            context.abort(grpc.StatusCode.UNAVAILABLE, "reader interrupted")
        yield node_pb2.ReadOutputResponse(next_cursor="two", terminal=True)


class RunStreamTest(unittest.IsolatedAsyncioTestCase):
    async def test_transports_resume_by_version_and_cursor(self):
        for use_async in (False, True):
            with self.subTest(use_async=use_async), ThreadPoolExecutor(max_workers=2) as pool:
                fixture = ReadServer()
                server = grpc.server(pool)
                run_pb2_grpc.add_RunControlServicer_to_server(fixture, server)
                node_pb2_grpc.add_NodeSandboxServicer_to_server(fixture, server)
                endpoint = f"127.0.0.1:{server.add_insecure_port('127.0.0.1:0')}"
                server.start()
                try:
                    if use_async:
                        async with AsyncAxernClient(endpoint, proxy_mode="direct") as client:
                            versions = [r.version async for r in client.watch_run("run", after_version=7, timeout=5)]
                            cursors = [e.next_cursor async for e in client.read_run_output("run", follow=True, timeout=5)]
                            with self.assertRaises(SandboxNotFoundError):
                                await anext(client.read_run_output("run", timeout=5))
                    else:
                        sync_client = AxernClient(endpoint, proxy_mode="direct")
                        try:
                            versions = [r.version for r in sync_client.watch_run("run", after_version=7, timeout=5)]
                            cursors = [e.next_cursor for e in sync_client.read_run_output("run", follow=True, timeout=5)]
                            with self.assertRaises(SandboxNotFoundError):
                                next(sync_client.read_run_output("run", timeout=5))
                        finally:
                            sync_client.close()
                finally:
                    server.stop(0).wait(5)
                self.assertEqual(versions, [8, 9])
                self.assertEqual(cursors, ["one", "two"])
                self.assertEqual(fixture.versions, [7, 8])
                self.assertEqual(fixture.cursors, [("alloc-a", c) for c in ("", "", "one", "")])

    async def test_output_lookup_consumes_the_stream_deadline(self):
        for use_async in (False, True):
            with self.subTest(use_async=use_async):
                client = AsyncAxernClient.__new__(AsyncAxernClient) if use_async else AxernClient.__new__(AxernClient)
                client._channel = Mock()
                clock = Mock(return_value=100.0)

                def lookup(*args, **kwargs):
                    clock.return_value = 105.0
                    return run_pb2.Run(allocation_id="alloc-a")

                get = AsyncMock(side_effect=lookup) if use_async else Mock(side_effect=lookup)
                timing = patch.object(asyncio.get_running_loop(), "time", clock) if use_async else patch("time.monotonic", clock)
                with timing, patch.object(client, "get_run", get), self.assertRaises(SandboxTimeoutError) as raised:
                    stream = client.read_run_output("run", timeout=5)
                    if use_async:
                        await anext(stream)
                    else:
                        next(stream)
                self.assertEqual(raised.exception.operation, "read run output")
                self.assertEqual(raised.exception.allocation_id, "alloc-a")
                client._channel.unary_stream.assert_not_called()


class ReadStreamBudgetTest(unittest.TestCase):
    def test_deadline_backoff_and_startup_grace(self):
        clock = Mock(return_value=0.0)
        retry = ReadStreamRetry(33, clock)
        timeout = SandboxTimeoutError("read timed out")
        self.assertFalse(retry.permits(grpc.StatusCode.NOT_FOUND))
        self.assertTrue(retry.permits(grpc.StatusCode.NOT_FOUND, waiting_for_output=True))
        clock.return_value = 30
        self.assertFalse(retry.permits(grpc.StatusCode.NOT_FOUND, waiting_for_output=True))
        self.assertEqual([retry.next_delay(timeout) for _ in range(7)], [0.1, 0.2, 0.4, 0.8, 1.6, 2.0, 2.0])
        clock.return_value = 32.75
        self.assertEqual(retry.next_delay(timeout), 0.25)
        retry.progress()
        self.assertEqual(retry.next_delay(timeout), 0.1)
        self.assertTrue(retry.permits(grpc.StatusCode.NOT_FOUND, waiting_for_output=True))
        clock.return_value = 33
        with self.assertRaises(SandboxTimeoutError):
            retry.next_delay(timeout)
