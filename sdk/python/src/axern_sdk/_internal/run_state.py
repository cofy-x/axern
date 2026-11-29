"""Public Run workload terminal states."""

from axern.control.run.v1 import run_pb2


def run_is_terminal(run: run_pb2.Run) -> bool:
    return run.status in {
        run_pb2.RUN_STATUS_SUCCEEDED,
        run_pb2.RUN_STATUS_FAILED,
        run_pb2.RUN_STATUS_CANCELLED,
    }
