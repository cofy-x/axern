package tunnelstate

import (
	"testing"

	tunnelv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/tunnel/v1"
)

func TestIsTerminal(t *testing.T) {
	for _, tc := range []struct {
		status   tunnelv1.TunnelSessionStatus
		terminal bool
	}{
		{tunnelv1.TunnelSessionStatus_TUNNEL_SESSION_STATUS_UNSPECIFIED, false},
		{tunnelv1.TunnelSessionStatus_TUNNEL_SESSION_STATUS_PENDING, false},
		{tunnelv1.TunnelSessionStatus_TUNNEL_SESSION_STATUS_RUNNING, false},
		{tunnelv1.TunnelSessionStatus_TUNNEL_SESSION_STATUS_DEGRADED, false},
		{tunnelv1.TunnelSessionStatus_TUNNEL_SESSION_STATUS_REVOKED, true},
		{tunnelv1.TunnelSessionStatus_TUNNEL_SESSION_STATUS_EXPIRED, true},
		{tunnelv1.TunnelSessionStatus_TUNNEL_SESSION_STATUS_FAILED, true},
		{tunnelv1.TunnelSessionStatus(99), false},
	} {
		if got := IsTerminal(tc.status); got != tc.terminal {
			t.Errorf("IsTerminal(%v) = %t, want %t", tc.status, got, tc.terminal)
		}
	}
}
