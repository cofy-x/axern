package tunnel

import (
	"context"
	"strings"
	"testing"
	"time"

	tunnelv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/tunnel/v1"
)

func TestDoctorAllocationSelectsActiveSessionAndReportsPeers(t *testing.T) {
	client := &fakeTunnelClient{
		listResp: &tunnelv1.ListTunnelSessionsResponse{Sessions: []*tunnelv1.TunnelSession{{
			SessionID:        "tun-1",
			AllocationID:     "alloc-a",
			Status:           tunnelv1.TunnelSessionStatus_TUNNEL_SESSION_STATUS_RUNNING,
			RelayID:          "relay-a",
			ClientEdgeTarget: "127.0.0.1:24317",
			BoundAddr:        "127.0.0.1:41000",
		}}},
		eventsResp: &tunnelv1.ListTunnelSessionEventsResponse{Events: []*tunnelv1.TunnelSessionEvent{
			{EventType: tunnelv1.TunnelSessionEventType_TUNNEL_SESSION_EVENT_TYPE_PAIRED},
			{EventType: tunnelv1.TunnelSessionEventType_TUNNEL_SESSION_EVENT_TYPE_CLIENT_CONNECTED},
			{EventType: tunnelv1.TunnelSessionEventType_TUNNEL_SESSION_EVENT_TYPE_NODE_CONNECTED},
			{EventType: tunnelv1.TunnelSessionEventType_TUNNEL_SESSION_EVENT_TYPE_CLIENT_DISCONNECTED, ReasonCode: tunnelv1.TunnelSessionEventReasonCode_TUNNEL_SESSION_EVENT_REASON_CODE_RELAY_PONG_TIMEOUT},
			{EventType: tunnelv1.TunnelSessionEventType_TUNNEL_SESSION_EVENT_TYPE_NODE_DISCONNECTED, Reason: "older node disconnect"},
		}},
	}
	report, err := New(client).Doctor(context.Background(), DoctorParams{
		AllocationID: "alloc-a",
		ProbeRelay:   func(context.Context, string, time.Duration) bool { return true },
	})
	if err != nil {
		t.Fatalf("Doctor returned error: %v", err)
	}
	if report.AllocationID != "alloc-a" || report.SessionID != "tun-1" {
		t.Fatalf("unexpected allocation selection: %+v", report)
	}
	if report.ClientPeer != "connected" || report.NodePeer != "connected" || report.Recommendation != "tunnel checks passed" || len(report.Problems) != 0 {
		t.Fatalf("unexpected peer summary: %+v", report)
	}
	if report.LastCloseReason != tunnelv1.TunnelSessionEventReasonCode_TUNNEL_SESSION_EVENT_REASON_CODE_RELAY_PONG_TIMEOUT.String() {
		t.Fatalf("last close reason = %q", report.LastCloseReason)
	}
}

func TestDoctorReportsDisconnectedClientOnRunningSession(t *testing.T) {
	client := &fakeTunnelClient{inspectResp: &tunnelv1.InspectTunnelSessionResponse{
		Session: &tunnelv1.TunnelSession{SessionID: "tun-1", Status: tunnelv1.TunnelSessionStatus_TUNNEL_SESSION_STATUS_RUNNING, BoundAddr: "127.0.0.1:41000"},
		Events: []*tunnelv1.TunnelSessionEvent{
			{EventType: tunnelv1.TunnelSessionEventType_TUNNEL_SESSION_EVENT_TYPE_NODE_CONNECTED},
			{EventType: tunnelv1.TunnelSessionEventType_TUNNEL_SESSION_EVENT_TYPE_CLIENT_DISCONNECTED, Reason: "upstream closed"},
			{EventType: tunnelv1.TunnelSessionEventType_TUNNEL_SESSION_EVENT_TYPE_CLIENT_CONNECTED},
			{EventType: tunnelv1.TunnelSessionEventType_TUNNEL_SESSION_EVENT_TYPE_NODE_DISCONNECTED, Reason: "older node disconnect"},
		},
	}}
	report, err := New(client).Doctor(context.Background(), DoctorParams{SessionID: "tun-1"})
	if err != nil {
		t.Fatal(err)
	}
	if report.ClientPeer != "disconnected" || report.NodePeer != "connected" || report.LastCloseReason != "upstream closed" {
		t.Fatalf("unexpected peer summary: %+v", report)
	}
	if len(report.Problems) != 1 || report.Problems[0] != "client peer is disconnected" || !strings.Contains(report.Recommendation, "local foreground CLI connector") {
		t.Fatalf("unexpected diagnosis: %+v", report)
	}
}

func TestDoctorRelayUnavailableRecommendation(t *testing.T) {
	client := &fakeTunnelClient{inspectResp: &tunnelv1.InspectTunnelSessionResponse{
		Session: &tunnelv1.TunnelSession{
			SessionID:        "tun-1",
			AllocationID:     "alloc-a",
			Status:           tunnelv1.TunnelSessionStatus_TUNNEL_SESSION_STATUS_RUNNING,
			ClientEdgeTarget: "127.0.0.1:24317",
			BoundAddr:        "127.0.0.1:41000",
		},
	}}
	report, err := New(client).Doctor(context.Background(), DoctorParams{
		SessionID:  "tun-1",
		ProbeRelay: func(context.Context, string, time.Duration) bool { return false },
	})
	if err != nil {
		t.Fatalf("Doctor returned error: %v", err)
	}
	if !strings.Contains(report.Recommendation, "relay") {
		t.Fatalf("recommendation = %q, want relay guidance", report.Recommendation)
	}
}
