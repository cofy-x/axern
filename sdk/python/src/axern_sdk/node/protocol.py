"""Protocol conversion helpers for node sandbox RPCs."""

from __future__ import annotations

from axern.common.file.v1 import file_pb2
from axern.node.sandbox.v1 import node_pb2
from axern_sdk.errors import SandboxConnectionError
from axern_sdk.node.models import ExecResult, ProcessEvent, SandboxFileInfo, SandboxFileKind


def exec_spec(
    argv: list[str],
    *,
    env: dict[str, str] | None,
    cwd: str,
    timeout_seconds: int,
    user: str,
    tty: bool,
) -> node_pb2.ExecSpec:
    return node_pb2.ExecSpec(
        argv=list(argv),
        env=dict(env or {}),
        cwd=cwd,
        timeout_seconds=timeout_seconds,
        user=user,
        tty=tty,
    )


def process_open_request(
    allocation_id: str, argv: list[str], *, cols: int, rows: int,
    env: dict[str, str] | None, cwd: str, timeout_seconds: int, user: str, tty: bool,
) -> node_pb2.ProcessRequest:
    if (cols == 0) != (rows == 0):
        raise ValueError("initial_cols and initial_rows must both be zero or both be positive")
    if cols < 0 or rows < 0:
        raise ValueError("initial_cols and initial_rows must both be positive")
    payload = node_pb2.ProcessOpen(
        allocation_id=allocation_id,
        spec=exec_spec(argv, env=env, cwd=cwd, timeout_seconds=timeout_seconds, user=user, tty=tty),
    )
    if cols:
        payload.initial_size.CopyFrom(node_pb2.TerminalResize(cols=cols, rows=rows))
    return node_pb2.ProcessRequest(open=payload)


class ExecOutputCollector:
    """Keep at most one MiB from each output stream and require a final exit status."""

    def __init__(self) -> None:
        self.stdout = bytearray()
        self.stderr = bytearray()
        self.stdout_truncated = False
        self.stderr_truncated = False
        self.exit_code: int | None = None

    @staticmethod
    def _append(buffer: bytearray, data: bytes) -> bool:
        remaining = (1 << 20) - len(buffer)
        buffer.extend(data[:remaining])
        return len(data) > remaining

    def consume(self, event: ProcessEvent) -> None:
        if event.stream == "stdout":
            self.stdout_truncated |= self._append(self.stdout, event.data)
        elif event.stream == "stderr":
            self.stderr_truncated |= self._append(self.stderr, event.data)
        elif event.exit_code is not None:
            self.exit_code = event.exit_code

    def result(self) -> ExecResult:
        if self.exit_code is None:
            raise SandboxConnectionError("sandbox process ended without exit status")
        return ExecResult(
            exit_code=self.exit_code, stdout=bytes(self.stdout), stderr=bytes(self.stderr),
            stdout_truncated=self.stdout_truncated, stderr_truncated=self.stderr_truncated,
        )


def file_info(info: file_pb2.SandboxFileInfo) -> SandboxFileInfo:
    return SandboxFileInfo(
        path=info.path,
        kind=file_kind(info.kind),
        size=info.size,
        mode=info.mode,
        mtime_ns=info.mtime_ns,
    )


def file_kind(kind: int) -> SandboxFileKind:
    if kind == file_pb2.SANDBOX_FILE_KIND_FILE:
        return SandboxFileKind.FILE
    if kind == file_pb2.SANDBOX_FILE_KIND_DIRECTORY:
        return SandboxFileKind.DIRECTORY
    if kind == file_pb2.SANDBOX_FILE_KIND_SYMLINK:
        return SandboxFileKind.SYMLINK
    if kind == file_pb2.SANDBOX_FILE_KIND_OTHER:
        return SandboxFileKind.OTHER
    return SandboxFileKind.UNSPECIFIED


def text_exec_result(result: ExecResult, *, encoding: str, errors: str) -> ExecResult:
    return ExecResult(
        exit_code=result.exit_code,
        stdout=result.stdout_text(encoding=encoding, errors=errors),
        stderr=result.stderr_text(encoding=encoding, errors=errors),
        stdout_truncated=result.stdout_truncated,
        stderr_truncated=result.stderr_truncated,
    )
