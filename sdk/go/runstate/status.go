// Package runstate describes the public Run workload lifecycle.
package runstate

import (
	"slices"

	runv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/run/v1"
)

func terminalStatuses() []runv1.RunStatus {
	return []runv1.RunStatus{
		runv1.RunStatus_RUN_STATUS_SUCCEEDED,
		runv1.RunStatus_RUN_STATUS_FAILED,
		runv1.RunStatus_RUN_STATUS_CANCELLED,
	}
}

// IsTerminal reports whether the workload has finished. Snapshot publication can continue afterward.
func IsTerminal(status runv1.RunStatus) bool {
	return slices.Contains(terminalStatuses(), status)
}

// TerminalNames returns the protobuf enum names for finished workload states.
func TerminalNames() []string {
	statuses := terminalStatuses()
	names := make([]string, len(statuses))
	for i, status := range statuses {
		names[i] = status.String()
	}
	return names
}
