"""Recover results over a loopback gRPC fixture exposing only read operations."""
import asyncio
from io import BytesIO
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import Mock

import grpc

from axern.control.run.v1 import run_pb2, run_pb2_grpc
from axern.node.sandbox.v1 import node_pb2, node_pb2_grpc
from axern_sdk import AsyncAxernClient, AxernClient


SDK = Path(__file__).resolve().parents[1]
DATA = b"verified worker result"


class OutputServer(run_pb2_grpc.RunControlServicer, node_pb2_grpc.NodeSandboxServicer):
    mode = "ok"
    run_lookups = 0

    def GetRun(self, request, context):
        self.run_lookups += 1
        if request.run_id != "run-a":
            context.abort(grpc.StatusCode.NOT_FOUND, "unknown run")
        return run_pb2.GetRunResponse(run=run_pb2.Run(id="run-a", allocation_id="alloc-a"))

    def GetSealedOutputManifest(self, request, context):
        if request.allocation_id != "alloc-a":
            context.abort(grpc.StatusCode.NOT_FOUND, "unknown allocation")
        output = node_pb2.SealedOutput(output_id="out-a", path="/job/result",
                                       size_bytes=len(DATA), sha256=hashlib.sha256(DATA).hexdigest(),
                                       status=node_pb2.SEALED_OUTPUT_STATUS_AVAILABLE)
        return node_pb2.GetSealedOutputManifestResponse(outputs=[output])

    def DownloadSealedOutput(self, request, context):
        if (request.allocation_id, request.output_id) != ("alloc-a", "out-a"):
            context.abort(grpc.StatusCode.NOT_FOUND, "unknown output")
        if request.offset:
            yield node_pb2.DownloadSealedOutputResponse(data=DATA[request.offset:], next_offset=len(DATA), eof=True)
            return
        yield node_pb2.DownloadSealedOutputResponse(data=DATA[:2], next_offset=3 if self.mode == "gap" else 2)
        if self.mode == "short":
            return
        if self.mode == "interrupt":
            context.abort(grpc.StatusCode.UNAVAILABLE, "caller disconnected")
        tail = DATA[2:] if self.mode == "ok" else b"x" * (len(DATA) - 2)
        yield node_pb2.DownloadSealedOutputResponse(data=tail, next_offset=len(DATA), eof=True)


class OutputRecoveryTest(unittest.TestCase):
    def setUp(self):
        pool = ThreadPoolExecutor(max_workers=2)
        self.addCleanup(pool.shutdown)
        self.fixture = OutputServer()
        server = grpc.server(pool)
        run_pb2_grpc.add_RunControlServicer_to_server(self.fixture, server)
        node_pb2_grpc.add_NodeSandboxServicer_to_server(self.fixture, server)
        self.endpoint = f"127.0.0.1:{server.add_insecure_port('127.0.0.1:0')}"
        server.start()
        self.addCleanup(lambda: server.stop(0).wait(5))
        directory = TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.target = Path(directory.name) / "result"

    def recover(self):
        env = {k: v for k, v in os.environ.items() if not k.startswith("AXERN_")}
        env.update(AXERN_ENDPOINT=self.endpoint, AXERN_PROXY_MODE="direct", PYTHONPATH=str(SDK / "src"))
        return subprocess.run([sys.executable, str(SDK / "examples/recover_sealed_output.py"),
                               "run-a", "out-a", str(self.target)], env=env,
                              capture_output=True, timeout=12, text=True)

    def test_fresh_clients_recover_without_restarting_work(self):
        for state in ("delivered", "already_delivered"):
            result = self.recover()
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertEqual(json.loads(result.stdout)["state"], state)
            self.assertEqual(self.target.read_bytes(), DATA)
        self.target.write_bytes(b"previous work")
        self.assertNotEqual(self.recover().returncode, 0)
        self.assertEqual(self.target.read_bytes(), b"previous work")

    def test_interruption_and_digest_mismatch_never_publish_partial_result(self):
        for mode in ("interrupt", "corrupt"):
            self.fixture.mode = mode
            with self.subTest(mode=mode):
                self.assertNotEqual(self.recover().returncode, 0)
                self.assertEqual(list(self.target.parent.iterdir()), [])
        self.fixture.mode = "ok"
        self.assertEqual(self.recover().returncode, 0)

    def download(self, use_async, sink, *, offset=0):
        async def download_async():
            async with AsyncAxernClient(self.endpoint, proxy_mode="direct") as client:
                return await client.download_sealed_output("run-a", "out-a", sink, offset=offset)

        if use_async:
            return asyncio.run(download_async())
        client = AxernClient(self.endpoint, proxy_mode="direct")
        try:
            return client.download_sealed_output("run-a", "out-a", sink, offset=offset)
        finally:
            client.close()

    def test_full_and_resumed_downloads_resolve_one_allocation_each(self):
        for use_async in (False, True):
            for offset in (0, 2, len(DATA)):
                with self.subTest(use_async=use_async, offset=offset):
                    lookups = self.fixture.run_lookups
                    sink = BytesIO()
                    output = self.download(use_async, sink, offset=offset)
                    self.assertEqual(output.output_id, "out-a")
                    self.assertEqual(sink.getvalue(), DATA[offset:])
                    self.assertEqual(self.fixture.run_lookups - lookups, 1)

    def test_download_rejects_discontinuous_truncated_and_corrupt_data(self):
        for use_async in (False, True):
            for mode, message in (("gap", "non-contiguous"), ("short", "size"), ("corrupt", "digest")):
                self.fixture.mode = mode
                with self.subTest(use_async=use_async, mode=mode), self.assertRaisesRegex(RuntimeError, message):
                    self.download(use_async, BytesIO())

    def test_full_download_requires_acknowledged_sink_writes(self):
        client = AxernClient(self.endpoint, proxy_mode="direct")
        self.addCleanup(client.close)
        for count in (0, None, len(DATA) + 1):
            sink = Mock()
            sink.write.return_value = count
            with self.subTest(count=count), self.assertRaises(OSError):
                client.download_sealed_output("run-a", "out-a", sink)
