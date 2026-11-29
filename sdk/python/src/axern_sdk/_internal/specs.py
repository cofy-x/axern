"""Shared request spec builders for SDK clients."""

from __future__ import annotations

from collections.abc import Iterable

from axern.control.capability.v1 import capability_pb2
from axern.control.common.v1 import common_pb2
from axern.control.environment.v1 import environment_pb2
from axern.control.run.v1 import run_pb2
from axern_sdk._internal.resources import ResourceQuantity, resource_spec
from axern_sdk.models import (
    DeclaredOutput,
    DeclaredOutputFormat,
    ImageMount,
    PrimaryUser,
    SecretEnvVar,
    SecretFile,
)
from axern_sdk.network_policy import NetworkPolicy


def environment_spec(
    *,
    namespace: str,
    image_ref: str,
    registry_credential_id: str,
    rootfs_readonly: bool,
) -> environment_pb2.EnvironmentSpec:
    if not image_ref:
        raise ValueError("image_ref is required")
    spec = environment_pb2.EnvironmentSpec(namespace=namespace)
    spec.image.CopyFrom(
        environment_pb2.EnvironmentImageSource(
            ref=image_ref,
            registry_credential_id=registry_credential_id,
            rootfs_readonly=rootfs_readonly,
        )
    )
    return spec


def execution_projections(
    *,
    image_mounts: Iterable[ImageMount] | None,
    secret_env: Iterable[SecretEnvVar] | None,
    secret_files: Iterable[SecretFile] | None,
) -> tuple[
    list[common_pb2.ImageMount],
    list[common_pb2.SecretEnvVar],
    list[common_pb2.SecretFile],
]:
    """Convert public immutable Run projections to their wire contract."""

    return (
        [
            common_pb2.ImageMount(image=value.image, target=value.target)
            for value in image_mounts or ()
        ],
        [
            common_pb2.SecretEnvVar(
                name=value.name,
                secret_id=value.secret_id,
                key=value.key,
                optional=value.optional,
            )
            for value in secret_env or ()
        ],
        [
            common_pb2.SecretFile(
                path=value.path,
                secret_id=value.secret_id,
                key=value.key,
                mode=value.mode,
                optional=value.optional,
            )
            for value in secret_files or ()
        ],
    )


def run_request(
    *,
    environment_id: str,
    workspace_id: str,
    argv: list[str] | None,
    namespace: str,
    env: dict[str, str] | None,
    cwd: str,
    network_policy: NetworkPolicy | None,
    request_cpu: ResourceQuantity,
    request_memory: ResourceQuantity,
    request_ephemeral_storage: ResourceQuantity,
    limit_cpu: ResourceQuantity,
    limit_memory: ResourceQuantity,
    limit_ephemeral_storage: ResourceQuantity,
    extension_capabilities: dict[str, str] | None,
    image_mounts: list[common_pb2.ImageMount],
    secret_env: list[common_pb2.SecretEnvVar],
    secret_files: list[common_pb2.SecretFile],
    declared_outputs: Iterable[DeclaredOutput] | None,
    rootfs_snapshot: bool,
    primary_user: PrimaryUser | None,
    labels: dict[str, str] | None,
) -> run_pb2.CreateRunRequest:
    return run_pb2.CreateRunRequest(
        namespace=namespace,
        environment_id=environment_id,
        workspace_id=workspace_id,
        config=common_pb2.ExecutionConfig(
            argv=list(argv or []),
            env=dict(env or {}),
            cwd=cwd,
            primary_user=(
                common_pb2.PrimaryUser(uid=primary_user.uid, gid=primary_user.gid)
                if primary_user is not None
                else None
            ),
            network=(
                common_pb2.NetworkSpec(egress_policy=network_policy._to_proto())
                if network_policy is not None
                else None
            ),
            resources=resource_spec(
                request_cpu=request_cpu,
                request_memory=request_memory,
                request_ephemeral_storage=request_ephemeral_storage,
                limit_cpu=limit_cpu,
                limit_memory=limit_memory,
                limit_ephemeral_storage=limit_ephemeral_storage,
            ),
            extension_capability_requirements=_extension_capability_requirements(
                extension_capabilities
            ),
            image_mounts=image_mounts,
            secret_env=secret_env,
            secret_files=secret_files,
            declared_outputs=_declared_output_protos(declared_outputs),
            rootfs_snapshot=(common_pb2.RootfsSnapshot() if rootfs_snapshot else None),
        ),
        labels=dict(labels or {}),
    )


def _extension_capability_requirements(
    values: dict[str, str] | None,
) -> list[capability_pb2.ExtensionCapabilityRequirement]:
    return [
        capability_pb2.ExtensionCapabilityRequirement(
            capability=capability_pb2.ExtensionCapability(name=name, value=value),
        )
        for name, value in sorted((values or {}).items())
    ]


def _declared_output_protos(
    values: Iterable[DeclaredOutput] | None,
) -> list[common_pb2.DeclaredOutput]:
    formats = {
        DeclaredOutputFormat.FILE: common_pb2.DECLARED_OUTPUT_FORMAT_FILE,
        DeclaredOutputFormat.TAR: common_pb2.DECLARED_OUTPUT_FORMAT_TAR,
    }
    return [
        common_pb2.DeclaredOutput(
            path=value.path, format=formats[value.format], media_type=value.media_type
        )
        for value in values or ()
    ]
