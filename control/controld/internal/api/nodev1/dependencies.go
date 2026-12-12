package nodev1

import (
	"context"
	"time"

	accessgrantkernel "github.com/cofy-x/axern/control/controld/internal/kernel/accessgrant"
	nodekernel "github.com/cofy-x/axern/control/controld/internal/kernel/node"
	tunnelkernel "github.com/cofy-x/axern/control/controld/internal/kernel/tunnel"
	controlnodev1 "github.com/cofy-x/axern/internal/proto/gen/axern/private/control/node/v1"
)

type NodeStore interface {
	RequireActive(ctx context.Context, nodeID string) error
}

type NodeReporter interface {
	Report(context.Context, nodekernel.ReportParams) ([]string, error)
}

type AllocationControl interface {
	BatchReportAllocationLifecycle(ctx context.Context, nodeID string, observations []*controlnodev1.AllocationLifecycleObservation, now time.Time) error
	BatchReportAllocationCapabilityConditions(ctx context.Context, nodeID string, reports []*controlnodev1.AllocationCapabilityConditionReport, now time.Time) error
	WatchAllocationAccessGrants(ctx context.Context, nodeID string, afterRevision int64, now time.Time) ([]*accessgrantkernel.Record, int64, error)
}

type TunnelControl interface{ tunnelkernel.NodeControl }

type Dependencies struct {
	Now         func() time.Time
	NodeStore   NodeStore
	Reporter    NodeReporter
	Allocations AllocationControl
	Tunnels     TunnelControl
}
