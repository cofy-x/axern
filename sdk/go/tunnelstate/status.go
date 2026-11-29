package tunnelstate

import (
	"slices"

	tunnelv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/tunnel/v1"
)

// TerminalStatuses returns the TunnelSession statuses from which a session
// cannot resume. The returned slice belongs to the caller.
func TerminalStatuses() []tunnelv1.TunnelSessionStatus {
	return []tunnelv1.TunnelSessionStatus{
		tunnelv1.TunnelSessionStatus_TUNNEL_SESSION_STATUS_REVOKED,
		tunnelv1.TunnelSessionStatus_TUNNEL_SESSION_STATUS_EXPIRED,
		tunnelv1.TunnelSessionStatus_TUNNEL_SESSION_STATUS_FAILED,
	}
}

// IsTerminal reports whether status is a known terminal TunnelSession status.
func IsTerminal(status tunnelv1.TunnelSessionStatus) bool {
	return slices.Contains(TerminalStatuses(), status)
}
