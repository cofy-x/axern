package runkernel

import (
	"context"
	"time"

	allocationkernel "github.com/cofy-x/axern/control/controld/internal/kernel/allocation"
	placementkernel "github.com/cofy-x/axern/control/controld/internal/kernel/placement"
	nodelifecyclev1 "github.com/cofy-x/axern/internal/proto/gen/axern/private/node/lifecycle/v1"
	capabilityv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/capability/v1"
	commonv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/common/v1"
	environmentv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/environment/v1"
	runv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/run/v1"
)

type AllocationRecord struct {
	Workspace              *nodelifecyclev1.WorkspaceBinding
	AllocationID           string
	NodeID                 string
	NodeTarget             string
	CapabilityRequirements []*capabilityv1.CapabilityRequirement
}

type EnvironmentStore interface {
	CreateEnvironment(ctx context.Context, params CreateEnvironmentParams, now time.Time) (*environmentv1.Environment, error)
	GetEnvironment(ctx context.Context, id string) (*environmentv1.Environment, error)
	ListEnvironments(ctx context.Context, filter *environmentv1.ListFilter) ([]*environmentv1.Environment, string, error)
	DeleteEnvironment(ctx context.Context, id string) (*environmentv1.Environment, error)
}

type RunStore interface {
	AdmitRun(ctx context.Context, params AdmitRunParams, now time.Time) (*runv1.Run, error)
	GetRun(ctx context.Context, id string) (*runv1.Run, error)
	WatchRun(ctx context.Context, id string, afterVersion int64) (*runv1.Run, error)
	ListRuns(ctx context.Context, filter *runv1.RunListFilter) ([]*runv1.Run, string, error)
	CancelRun(ctx context.Context, runID string, now time.Time) (*runv1.Run, error)
}

type CreateEnvironmentParams struct {
	Spec         *environmentv1.EnvironmentSpec
	ResolvedSpec *environmentv1.ResolvedEnvironmentSpec
	Labels       map[string]string
}

type CreateParams struct {
	WorkspaceID   string
	Namespace     string
	EnvironmentID string
	Config        *commonv1.ExecutionConfig
	Labels        map[string]string
}

// AdmitRunParams groups the user-shaped run admission input. The candidate set
// is part of the same admission decision, so it stays in this object instead of
// trailing as another positional argument.
type AdmitRunParams struct {
	WorkspaceID string
	Namespace   string
	Environment *environmentv1.Environment
	Config      *commonv1.ExecutionConfig
	Labels      map[string]string
	Candidates  []*placementkernel.Candidate
}

type ReconcileStore interface {
	LoadStartAllocation(ctx context.Context, allocationID string) (*StartAllocation, error)
	CompleteAllocationStart(ctx context.Context, allocationID, claimOwner string, conditions *capabilityv1.CapabilityConditionSet, now time.Time) error
	CompleteAllocationRelease(ctx context.Context, allocationID, claimOwner string, snapshot *allocationkernel.ReleaseResult, now time.Time) error
	CompleteAllocationReleaseAcknowledgement(ctx context.Context, allocationID, claimOwner string, now time.Time) error
	MarkRootfsSnapshotFailed(ctx context.Context, allocationID, claimOwner, message string, now time.Time) error
	MarkAllocationCreateFailed(ctx context.Context, allocationID, claimOwner string, message string, now time.Time) (*runv1.Run, error)
	ClaimDueReconcileItems(ctx context.Context, owner string, limit int, now time.Time, claimTTL time.Duration) ([]allocationkernel.ReconcileItem, error)
	RenewReconcileClaim(ctx context.Context, allocationID, owner string, intent allocationkernel.ReconcileIntent, now time.Time, claimTTL time.Duration) (bool, error)
	ScheduleClaimedReconcile(ctx context.Context, req allocationkernel.ScheduleReconcileRequest, owner string, now time.Time) (bool, error)
	WaitReconcileWork(ctx context.Context) error
}

type StartAllocation struct {
	Run         *runv1.Run
	Environment *environmentv1.Environment
	Allocation  *AllocationRecord
}
