"""User-facing resource quantity parsing."""

from __future__ import annotations

import re
from decimal import Decimal, InvalidOperation

from axern.control.common.v1 import common_pb2

_DECIMAL_RE = re.compile(r"^\+?(\d+|\d*\.\d+)$")
ResourceQuantity = str | int | float


def cpu_milli(name: str, value: ResourceQuantity = "") -> int:
    value = _quantity_text(name, value)
    if not value:
        return 0
    if value.startswith("-"):
        raise ValueError(f"{name} must be >= 0")
    if value.endswith("m"):
        return _scaled_decimal(name, value[:-1], 1)
    return _scaled_decimal(name, value, 1000)


def memory_bytes(name: str, value: ResourceQuantity = "") -> int:
    value = _quantity_text(name, value)
    if not value:
        return 0
    if value.startswith("-"):
        raise ValueError(f"{name} must be >= 0")
    number, factor = _split_memory(value)
    return _scaled_decimal(name, number, factor)


def _split_memory(value: str) -> tuple[str, int]:
    units = (
        ("tib", 1024**4),
        ("gib", 1024**3),
        ("mib", 1024**2),
        ("kib", 1024),
        ("ti", 1024**4),
        ("gi", 1024**3),
        ("mi", 1024**2),
        ("ki", 1024),
        ("tb", 1000**4),
        ("gb", 1000**3),
        ("mb", 1000**2),
        ("kb", 1000),
        ("b", 1),
    )
    lower = value.lower()
    for suffix, factor in units:
        if lower.endswith(suffix):
            return value[: -len(suffix)].strip(), factor
    return value, 1


def _quantity_text(name: str, value: ResourceQuantity) -> str:
    if isinstance(value, bool):
        raise ValueError(f"{name} must be a resource quantity")
    if isinstance(value, int | float):
        return str(value)
    return value.strip()


def _scaled_decimal(name: str, value: str, scale: int) -> int:
    value = value.strip()
    if not value:
        raise ValueError(f"{name} is required")
    if not _DECIMAL_RE.match(value):
        raise ValueError(f"{name} must be a decimal number")
    try:
        quantity = Decimal(value) * scale
    except InvalidOperation as exc:
        raise ValueError(f"{name} must be a decimal number") from exc
    if not quantity.is_finite():
        raise ValueError(f"{name} must be a decimal number")
    if quantity < 0:
        raise ValueError(f"{name} must be >= 0")
    if quantity != quantity.to_integral_value():
        raise ValueError(f"{name} must resolve to a whole unit")
    return int(quantity)


def resource_spec(
    *,
    request_cpu: ResourceQuantity = "",
    request_memory: ResourceQuantity = "",
    request_ephemeral_storage: ResourceQuantity = "",
    limit_cpu: ResourceQuantity = "",
    limit_memory: ResourceQuantity = "",
    limit_ephemeral_storage: ResourceQuantity = "",
) -> common_pb2.ResourceSpec | None:
    request_cpu_milli = cpu_milli("request_cpu", request_cpu)
    request_memory_bytes = memory_bytes("request_memory", request_memory)
    request_ephemeral_storage_bytes = memory_bytes(
        "request_ephemeral_storage", request_ephemeral_storage
    )
    limit_cpu_milli = cpu_milli("limit_cpu", limit_cpu)
    limit_memory_bytes = memory_bytes("limit_memory", limit_memory)
    limit_ephemeral_storage_bytes = memory_bytes(
        "limit_ephemeral_storage", limit_ephemeral_storage
    )

    resources = common_pb2.ResourceSpec()
    if (
        request_cpu_milli > 0
        or request_memory_bytes > 0
        or request_ephemeral_storage_bytes > 0
    ):
        resources.requests.cpu_milli = request_cpu_milli
        resources.requests.memory_bytes = request_memory_bytes
        resources.requests.ephemeral_storage_bytes = request_ephemeral_storage_bytes
    if (
        limit_cpu_milli > 0
        or limit_memory_bytes > 0
        or limit_ephemeral_storage_bytes > 0
    ):
        resources.limits.cpu_milli = limit_cpu_milli
        resources.limits.memory_bytes = limit_memory_bytes
        resources.limits.ephemeral_storage_bytes = limit_ephemeral_storage_bytes
    if not resources.HasField("requests") and not resources.HasField("limits"):
        return None
    return resources
