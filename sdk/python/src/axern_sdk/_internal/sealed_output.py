"""Manifest projection and streaming integrity checks for sealed Run outputs."""

import hashlib
from typing import BinaryIO

from axern.control.common.v1 import common_pb2
from axern.node.sandbox.v1 import node_pb2
from axern_sdk.models import DeclaredOutputFormat, SealedOutput


def sealed_output_from_proto(value: node_pb2.SealedOutput) -> SealedOutput:
    formats = {
        common_pb2.DECLARED_OUTPUT_FORMAT_FILE: DeclaredOutputFormat.FILE,
        common_pb2.DECLARED_OUTPUT_FORMAT_TAR: DeclaredOutputFormat.TAR,
    }
    status = (
        node_pb2.SealedOutputStatus.Name(value.status)
        .removeprefix("SEALED_OUTPUT_STATUS_")
        .lower()
    )
    return SealedOutput(
        output_id=value.output_id,
        path=value.path,
        size_bytes=value.size_bytes,
        sha256=value.sha256,
        media_type=value.media_type,
        format=formats.get(value.format),
        status=status,
        reason=value.reason,
        sealed_at=value.sealed_at.ToDatetime() if value.HasField("sealed_at") else None,
        expires_at=value.expires_at.ToDatetime()
        if value.HasField("expires_at")
        else None,
    )


class SealedOutputWriter:
    def __init__(
        self, manifest: list[SealedOutput], output_id: str, destination: BinaryIO, offset: int
    ) -> None:
        output = next((entry for entry in manifest if entry.output_id == output_id), None)
        if output is None or output.status != "available":
            raise RuntimeError(f"sealed output {output_id} is not available")
        self._output = output
        self._destination = destination
        self._position = offset
        self._digest = hashlib.sha256() if offset == 0 else None

    def write(self, response: node_pb2.DownloadSealedOutputResponse) -> None:
        data = response.data
        if response.next_offset != self._position + len(data):
            raise RuntimeError("sealed output returned a non-contiguous offset")
        remaining = memoryview(data)
        while remaining:
            written = self._destination.write(remaining)
            if written is None or written <= 0:
                raise OSError("sealed output destination made no write progress")
            if written > len(remaining):
                raise OSError("sealed output destination reported more bytes than supplied")
            remaining = remaining[written:]
        if self._digest is not None:
            self._digest.update(data)
        self._position = response.next_offset

    def finish(self) -> SealedOutput:
        if self._position != self._output.size_bytes:
            raise RuntimeError("sealed output size does not match its manifest")
        if self._digest is not None and self._digest.hexdigest() != self._output.sha256:
            raise RuntimeError("sealed output digest does not match its manifest")
        return self._output
