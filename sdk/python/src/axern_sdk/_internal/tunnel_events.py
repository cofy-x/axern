"""Tunnel peer state derived from control-plane session events."""

from collections.abc import Iterable

from axern.control.tunnel.v1 import tunnel_pb2


def client_connected(events: Iterable[tunnel_pb2.TunnelSessionEvent]) -> bool:
    """Read the first client transition in the newest-first event list."""
    for event in events:
        if event.event_type == tunnel_pb2.TUNNEL_SESSION_EVENT_TYPE_CLIENT_CONNECTED:
            return True
        if event.event_type == tunnel_pb2.TUNNEL_SESSION_EVENT_TYPE_CLIENT_DISCONNECTED:
            return False
    return False
