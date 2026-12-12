// Package nodereport defines the private contract for node reports to control.
package nodereport

import commonv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/common/v1"

// MaxBatchSize limits a single Allocation lifecycle or capability-condition report RPC.
const MaxBatchSize = 256

// ValidLifecycleState identifies the lifecycle observations a node can report.
// Control owns binding and release of the Allocation.
func ValidLifecycleState(state commonv1.AllocationLifecycleState) bool {
	switch state {
	case commonv1.AllocationLifecycleState_ALLOCATION_LIFECYCLE_STATE_STARTING,
		commonv1.AllocationLifecycleState_ALLOCATION_LIFECYCLE_STATE_ACTIVE,
		commonv1.AllocationLifecycleState_ALLOCATION_LIFECYCLE_STATE_STOPPED:
		return true
	default:
		return false
	}
}
