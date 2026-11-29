// Package tunnelstate interprets TunnelSession statuses and peer events.
package tunnelstate

import tunnelv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/tunnel/v1"

// PeerState is the last observed connection state. Its zero value means that
// the returned history contains no connection event for that peer.
type PeerState string

const (
	Connected    PeerState = "connected"
	Disconnected PeerState = "disconnected"
)

// PeerObservations summarizes client and node events for one TunnelSession.
type PeerObservations struct {
	Client         PeerState
	Node           PeerState
	LastDisconnect *tunnelv1.TunnelSessionEvent
}

// LatestPeers reads a newest-first event list from ListTunnelSessionEvents or
// InspectTunnelSession. LastDisconnect is retained even after a reconnection.
func LatestPeers(events []*tunnelv1.TunnelSessionEvent) PeerObservations {
	var peers PeerObservations
	for _, event := range events {
		var peer *PeerState
		var state PeerState
		switch event.GetEventType() {
		case tunnelv1.TunnelSessionEventType_TUNNEL_SESSION_EVENT_TYPE_CLIENT_CONNECTED:
			peer, state = &peers.Client, Connected
		case tunnelv1.TunnelSessionEventType_TUNNEL_SESSION_EVENT_TYPE_CLIENT_DISCONNECTED:
			peer, state = &peers.Client, Disconnected
		case tunnelv1.TunnelSessionEventType_TUNNEL_SESSION_EVENT_TYPE_NODE_CONNECTED:
			peer, state = &peers.Node, Connected
		case tunnelv1.TunnelSessionEventType_TUNNEL_SESSION_EVENT_TYPE_NODE_DISCONNECTED:
			peer, state = &peers.Node, Disconnected
		default:
			continue
		}
		if *peer == "" {
			*peer = state
		}
		if state == Disconnected && peers.LastDisconnect == nil {
			peers.LastDisconnect = event
		}
	}
	return peers
}
