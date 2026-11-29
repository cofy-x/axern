from __future__ import annotations

import inspect
import unittest
from dataclasses import fields
from typing import Any, cast

from google.protobuf import text_format

from axern.control.common.v1 import common_pb2
from axern.control.run.v1 import run_pb2
from axern_sdk import (
    AsyncAxernClient,
    AsyncSandbox,
    AxernClient,
    DeclaredOutput,
    DeclaredOutputFormat,
    ImageMount,
    NetworkPolicy,
    PrimaryUser,
    Sandbox,
    SecretEnvVar,
    SecretFile,
)


class _RunStub:
    def __init__(self) -> None:
        self.request: run_pb2.CreateRunRequest | None = None
        self.timeout: float | None = None
        self.calls = 0

    def SubmitRun(self, request, timeout=None):
        self.calls += 1
        self.timeout = timeout
        self.request = request
        return run_pb2.CreateRunResponse(run=run_pb2.Run(id="run-1"))


class _AsyncRunStub:
    def __init__(self) -> None:
        self.request: run_pb2.CreateRunRequest | None = None
        self.timeout: float | None = None
        self.calls = 0

    async def SubmitRun(self, request, timeout=None):
        self.calls += 1
        self.timeout = timeout
        self.request = request
        return run_pb2.CreateRunResponse(run=run_pb2.Run(id="run-1"))


class RunSpecTest(unittest.TestCase):
    def test_deny_all_and_omitted_policy_have_distinct_wire_contracts(self) -> None:
        client = AxernClient.__new__(AxernClient)
        stub = _RunStub()
        cast(Any, client).runs = stub

        client.create_run(environment_id="env-1", network_policy=NetworkPolicy.deny_all())
        assert stub.request is not None
        policy = stub.request.config.network.egress_policy
        self.assertEqual(policy.WhichOneof("policy"), "strict")
        self.assertEqual(len(policy.strict.allowed_domains), 0)
        self.assertEqual(len(policy.strict.allowed_cidrs), 0)

        client.create_run(environment_id="env-1")
        assert stub.request is not None
        self.assertFalse(stub.request.config.HasField("network"))

    def test_sync_create_run_builds_projection_contract(self) -> None:
        client = AxernClient.__new__(AxernClient)
        stub = _RunStub()
        cast(Any, client).runs = stub

        client.create_run(
            environment_id="env-1",
            rootfs_snapshot=True,
            primary_user=PrimaryUser(uid=1000, gid=0),
            image_mounts=(
                ImageMount("registry.example/tool@sha256:aaa", "/__tool"),
                ImageMount("registry.example/data@sha256:bbb", "/__data"),
            ),
            secret_env=(
                SecretEnvVar("WORKLOAD_TOKEN", "secret-workload", "token"),
                SecretEnvVar(
                    "OPTIONAL_TOKEN",
                    "secret-optional",
                    "token",
                    optional=True,
                ),
            ),
            secret_files=(
                SecretFile(
                    "/run/secrets/config",
                    "secret-config",
                    "config.json",
                    mode=0o440,
                ),
            ),
        )

        assert stub.request is not None
        config = stub.request.config
        self.assertEqual(
            [(item.image, item.target) for item in config.image_mounts],
            [
                ("registry.example/tool@sha256:aaa", "/__tool"),
                ("registry.example/data@sha256:bbb", "/__data"),
            ],
        )
        self.assertTrue(config.HasField("rootfs_snapshot"))
        self.assertEqual(config.primary_user.uid, 1000)
        self.assertTrue(config.primary_user.HasField("gid"))
        self.assertEqual(config.primary_user.gid, 0)
        self.assertEqual(
            [
                (item.name, item.secret_id, item.key, item.optional)
                for item in config.secret_env
            ],
            [
                ("WORKLOAD_TOKEN", "secret-workload", "token", False),
                ("OPTIONAL_TOKEN", "secret-optional", "token", True),
            ],
        )
        self.assertEqual(
            [
                (item.path, item.secret_id, item.key, item.mode, item.optional)
                for item in config.secret_files
            ],
            [
                (
                    "/run/secrets/config",
                    "secret-config",
                    "config.json",
                    0o440,
                    False,
                )
            ],
        )

    def test_empty_projection_collections_stay_empty(self) -> None:
        client = AxernClient.__new__(AxernClient)
        stub = _RunStub()
        cast(Any, client).runs = stub

        client.create_run(
            environment_id="env-1",
            image_mounts=(),
            secret_env=(),
            secret_files=(),
        )

        assert stub.request is not None
        self.assertEqual(list(stub.request.config.image_mounts), [])
        self.assertEqual(list(stub.request.config.secret_env), [])
        self.assertEqual(list(stub.request.config.secret_files), [])

    def test_public_facades_expose_the_same_projection_parameters(self) -> None:
        names = ("image_mounts", "secret_env", "secret_files")
        for target in (
            AxernClient.create_run,
            AsyncAxernClient.create_run,
            Sandbox,
            AsyncSandbox,
        ):
            with self.subTest(target=target):
                parameters = inspect.signature(target).parameters
                for name in names:
                    self.assertIn(name, parameters)

        self.assertIn(
            "rootfs_snapshot", inspect.signature(AxernClient.create_run).parameters
        )
        self.assertIn(
            "rootfs_snapshot", inspect.signature(AsyncAxernClient.create_run).parameters
        )
        self.assertNotIn("rootfs_snapshot", inspect.signature(Sandbox).parameters)
        self.assertNotIn("rootfs_snapshot", inspect.signature(AsyncSandbox).parameters)

    def test_public_models_cannot_carry_plaintext_or_writable_mount_intent(
        self,
    ) -> None:
        self.assertEqual(
            [field.name for field in fields(ImageMount)], ["image", "target"]
        )
        self.assertEqual(
            [field.name for field in fields(SecretEnvVar)],
            ["name", "secret_id", "key", "optional"],
        )
        self.assertEqual(
            [field.name for field in fields(SecretFile)],
            ["path", "secret_id", "key", "mode", "optional"],
        )
        self.assertEqual(
            [field.name for field in common_pb2.ImageMount.DESCRIPTOR.fields],
            ["image", "target"],
        )


class AsyncRunSpecTest(unittest.IsolatedAsyncioTestCase):
    async def test_submit_run_clients_preserve_the_same_wire_request_and_timeout(
        self,
    ) -> None:
        sync = AxernClient.__new__(AxernClient)
        sync_stub = _RunStub()
        cast(Any, sync).runs = sync_stub
        async_client = AsyncAxernClient.__new__(AsyncAxernClient)
        async_stub = _AsyncRunStub()
        raw = cast(Any, async_client)
        raw._channel = object()
        raw._loop = None
        raw._environments = object()
        raw._runs = async_stub

        sync.create_run(environment_id="env")
        await async_client.create_run(environment_id="env")
        default = run_pb2.CreateRunRequest(
            namespace="default",
            environment_id="env",
            config=common_pb2.ExecutionConfig(),
        )
        self.assertEqual((sync_stub.request, async_stub.request), (default, default))
        self.assertEqual((sync_stub.timeout, async_stub.timeout), (120.0, 120.0))

        def options() -> dict[str, Any]:
            return dict(
                environment_id="env",
                workspace_id="ws",
                namespace="ns",
                argv=["/bin/task"],
                cwd="/job",
                env={"INPUT": "value"},
                labels={"job": "test"},
                primary_user=PrimaryUser(1001, 0),
                rootfs_snapshot=True,
                network_policy=NetworkPolicy.deny_all(),
                extension_capabilities={"b": "2", "a": "1"},
                request_cpu="500m",
                request_memory=0,
                request_ephemeral_storage="2Ki",
                limit_cpu=0,
                limit_memory="1Mi",
                limit_ephemeral_storage=0,
                image_mounts=iter([ImageMount("img:tag", "/tools")]),
                secret_env=iter([SecretEnvVar("TOKEN", "secret", "key")]),
                secret_files=iter(
                    [SecretFile("/key", "secret", "file", mode=0o440, optional=True)]
                ),
                declared_outputs=iter(
                    [
                        DeclaredOutput(
                            "/result", DeclaredOutputFormat.TAR, "application/x-tar"
                        )
                    ]
                ),
                timeout=None,
            )

        self.assertEqual(sync.create_run(**options()).id, "run-1")
        self.assertEqual((await async_client.create_run(**options())).id, "run-1")
        expected = text_format.Parse(
            """
            namespace: "ns" environment_id: "env" workspace_id: "ws"
            labels { key: "job" value: "test" }
            config {
              argv: "/bin/task" cwd: "/job" env { key: "INPUT" value: "value" }
              primary_user { uid: 1001 gid: 0 } rootfs_snapshot {}
              network { egress_policy { strict {} } }
              extension_capability_requirements { capability { name: "a" value: "1" } }
              extension_capability_requirements { capability { name: "b" value: "2" } }
              resources {
                requests { cpu_milli: 500 ephemeral_storage_bytes: 2048 }
                limits { memory_bytes: 1048576 }
              }
              image_mounts { image: "img:tag" target: "/tools" }
              secret_env { name: "TOKEN" secret_id: "secret" key: "key" }
              secret_files { path: "/key" secret_id: "secret" key: "file" mode: 288 optional: true }
              declared_outputs { path: "/result" format: DECLARED_OUTPUT_FORMAT_TAR media_type: "application/x-tar" }
            }
            """,
            run_pb2.CreateRunRequest(),
        )
        self.assertEqual((sync_stub.request, async_stub.request), (expected, expected))
        self.assertEqual((sync_stub.timeout, async_stub.timeout), (None, None))

        with self.assertRaises(ValueError):
            sync.create_run(environment_id="env", limit_cpu="-1")
        with self.assertRaises(ValueError):
            await async_client.create_run(environment_id="env", limit_cpu="-1")
        self.assertEqual((sync_stub.calls, async_stub.calls), (2, 2))


if __name__ == "__main__":
    unittest.main()
