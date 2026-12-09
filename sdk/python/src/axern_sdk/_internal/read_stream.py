"""Deadline and reconnect policy for idempotent Run reads."""

from collections.abc import Callable

import grpc

from axern_sdk.errors import SandboxTimeoutError


class ReadStreamRetry:
    def __init__(self, timeout: float | None, clock: Callable[[], float]) -> None:
        self._clock = clock
        self._deadline = None if timeout is None else clock() + timeout
        self.progress()

    def progress(self) -> None:
        self._delay = 0.1
        self._missing_since: float | None = None

    def remaining(self, timeout_error: SandboxTimeoutError) -> float | None:
        if self._deadline is None:
            return None
        remaining = self._deadline - self._clock()
        if remaining <= 0:
            raise timeout_error
        return remaining

    def next_delay(self, timeout_error: SandboxTimeoutError) -> float:
        remaining = self.remaining(timeout_error)
        delay = self._delay
        self._delay = min(2.0, delay * 2)
        return delay if remaining is None else min(delay, remaining)

    def permits(self, code: grpc.StatusCode, *, waiting_for_output: bool = False) -> bool:
        if waiting_for_output and code == grpc.StatusCode.NOT_FOUND:
            now = self._clock()
            if self._missing_since is None:
                self._missing_since = now
            return now - self._missing_since < 30
        return code in {grpc.StatusCode.UNAVAILABLE, grpc.StatusCode.DEADLINE_EXCEEDED}
