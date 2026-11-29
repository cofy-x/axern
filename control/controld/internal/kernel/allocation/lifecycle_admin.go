package allocationkernel

import (
	"strings"

	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
)

const (
	MaxLifecycleRetryListLimit     = 100
	DefaultLifecycleRetryListLimit = 50
)

func NormalizeLifecycleRetryFilter(in LifecycleRetryFilter) LifecycleRetryFilter {
	out := LifecycleRetryFilter{
		DueOnly: in.DueOnly,
		Limit:   in.Limit,
	}
	if out.Limit <= 0 {
		out.Limit = DefaultLifecycleRetryListLimit
	}
	if out.Limit > MaxLifecycleRetryListLimit {
		out.Limit = MaxLifecycleRetryListLimit
	}
	return out
}

func (action LifecycleRetryAction) Normalize() (LifecycleRetryAction, error) {
	action.AllocationID = strings.TrimSpace(action.AllocationID)
	action.OperatorReason = strings.TrimSpace(action.OperatorReason)
	if action.AllocationID == "" {
		return action, grpcstatus.Error(codes.InvalidArgument, "allocation_id is required")
	}
	if action.OperatorReason == "" {
		return action, grpcstatus.Error(codes.InvalidArgument, "operator_reason is required")
	}
	return action, nil
}
