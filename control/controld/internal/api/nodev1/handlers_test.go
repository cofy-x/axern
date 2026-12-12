package nodev1

import (
	"context"
	"strconv"
	"testing"
	"time"

	accessgrantkernel "github.com/cofy-x/axern/control/controld/internal/kernel/accessgrant"
	allocationkernel "github.com/cofy-x/axern/control/controld/internal/kernel/allocation"
	nodekernel "github.com/cofy-x/axern/control/controld/internal/kernel/node"
	"github.com/cofy-x/axern/control/controld/internal/testutil/controldtest"
	controlnodev1 "github.com/cofy-x/axern/internal/proto/gen/axern/private/control/node/v1"
	capabilitycontract "github.com/cofy-x/axern/lib/go/nodecapability"
	capabilityv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/capability/v1"
	commonv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/common/v1"
	tunnelv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/tunnel/v1"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestPublishNodeSnapshotRequiresRuntimeSlotContract(t *testing.T) {
	server := New(Dependencies{})

	_, err := server.PublishNodeSnapshot(context.Background(), &controlnodev1.PublishNodeSnapshotRequest{
		NodeID: "node-a", NodeTarget: "127.0.0.1:25000",
		Summary: &controlnodev1.NodeSummary{Pools: &controlnodev1.PoolsSummary{}},
	})
	if grpcstatus.Code(err) != codes.InvalidArgument {
		t.Fatalf("PublishNodeSnapshot() error = %v, want InvalidArgument", err)
	}
	if got := grpcstatus.Convert(err).Message(); got != "summary.pools.runtime_slots is required" {
		t.Fatalf("PublishNodeSnapshot() error message = %q", got)
	}
}

func TestPublishNodeSnapshotRequiresReachableNodeTarget(t *testing.T) {
	server := New(Dependencies{})
	request := &controlnodev1.PublishNodeSnapshotRequest{
		NodeID:  "node-a",
		Summary: &controlnodev1.NodeSummary{Pools: &controlnodev1.PoolsSummary{RuntimeSlots: &controlnodev1.PoolState{}}},
	}
	for _, target := range []string{"", "node-a", "node-a:0", "node-a:65536"} {
		request.NodeTarget = target
		if _, err := server.PublishNodeSnapshot(context.Background(), request); grpcstatus.Code(err) != codes.InvalidArgument {
			t.Fatalf("PublishNodeSnapshot(node_target=%q) error = %v, want InvalidArgument", target, err)
		}
	}
}

type executionAuthorityReporterStub struct{ allocationIDs []string }

func (s executionAuthorityReporterStub) Report(context.Context, nodekernel.ReportParams) ([]string, error) {
	return append([]string(nil), s.allocationIDs...), nil
}

func TestPublishNodeSnapshotReturnsCompleteExecutionAuthoritySnapshot(t *testing.T) {
	server := New(Dependencies{
		Reporter: executionAuthorityReporterStub{allocationIDs: []string{"alloc-a", "alloc-b"}},
		Now:      time.Now,
	})
	response, err := server.PublishNodeSnapshot(context.Background(), &controlnodev1.PublishNodeSnapshotRequest{
		NodeID: "node-a", NodeTarget: "127.0.0.1:25000",
		Summary: &controlnodev1.NodeSummary{
			Pools: &controlnodev1.PoolsSummary{RuntimeSlots: &controlnodev1.PoolState{}},
		},
	})
	if err != nil {
		t.Fatalf("PublishNodeSnapshot() error = %v", err)
	}
	if len(response.GetExecutionLeases()) != 2 {
		t.Fatalf("execution leases = %#v", response.GetExecutionLeases())
	}
	for i, allocationID := range []string{"alloc-a", "alloc-b"} {
		lease := response.GetExecutionLeases()[i]
		if lease.GetAllocationID() != allocationID || lease.GetTtlSeconds() != int64(allocationkernel.ExecutionLeaseTTL/time.Second) {
			t.Fatalf("execution lease %d = %#v", i, lease)
		}
	}
}

func TestValidateNodeMemoryBudgetRequiresCanonicalFreshSummary(t *testing.T) {
	now := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)
	summary := controldtest.ReadySummary(now)
	summary.Capacity.MemoryBytes = 16 << 30
	summary.Allocatable.MemoryBytes = 7 << 30
	summary.MemoryBudget = &controlnodev1.NodeMemoryBudget{
		SourceAllocatableBytes: 8 << 30, SystemReserveBytes: 1 << 30, CapacityIdentity: "boot:mount:root:sandbox",
		Mode:      controlnodev1.NodeMemoryBudgetMode_NODE_MEMORY_BUDGET_MODE_CGROUP_V2,
		SampledAt: timestamppb.New(now),
	}
	if err := validateNodeMemoryBudget(summary, now); err != nil {
		t.Fatalf("validateNodeMemoryBudget() error = %v", err)
	}
	summary.Allocatable.MemoryBytes++
	if err := validateNodeMemoryBudget(summary, now); err == nil {
		t.Fatal("validateNodeMemoryBudget() accepted mismatched allocatable")
	}
	summary.Allocatable.MemoryBytes--
	summary.MemoryBudget.SampledAt = timestamppb.New(now.Add(-time.Minute))
	if err := validateNodeMemoryBudget(summary, now); err == nil {
		t.Fatal("validateNodeMemoryBudget() accepted stale sample")
	}
}

func TestBatchReportAllocationLifecycleAuthenticatesAndForwardsBatch(t *testing.T) {
	now := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	nodeStore := controldtest.NewMemoryNodeStore()
	nodeStore.Admit("node-a", now)
	if _, err := nodeStore.Report(context.Background(), nodekernel.ReportParams{
		NodeID:  "node-a",
		Summary: controldtest.ReadySummary(now),
		Now:     now,
	}); err != nil {
		t.Fatalf("report node: %v", err)
	}
	allocations := &fakeAllocationControl{}
	server := New(Dependencies{
		Now:         func() time.Time { return now },
		NodeStore:   nodeStore,
		Allocations: allocations,
	})
	observations := []*controlnodev1.AllocationLifecycleObservation{
		{AllocationID: "alloc-1", State: commonv1.AllocationLifecycleState_ALLOCATION_LIFECYCLE_STATE_STARTING, ObservedAt: timestamppb.New(now)},
		{AllocationID: "alloc-2", State: commonv1.AllocationLifecycleState_ALLOCATION_LIFECYCLE_STATE_ACTIVE, ObservedAt: timestamppb.New(now)},
		{AllocationID: "alloc-3", State: commonv1.AllocationLifecycleState_ALLOCATION_LIFECYCLE_STATE_STOPPED, ObservedAt: timestamppb.New(now)},
	}

	if _, err := server.BatchReportAllocationLifecycle(context.Background(), &controlnodev1.BatchReportAllocationLifecycleRequest{
		NodeID:       "node-a",
		Observations: observations,
	}); err != nil {
		t.Fatalf("BatchReportAllocationLifecycle() error = %v", err)
	}
	if allocations.calls != 1 || allocations.nodeID != "node-a" || len(allocations.observations) != len(observations) {
		t.Fatalf("allocation control call = calls:%d node:%q observations:%d", allocations.calls, allocations.nodeID, len(allocations.observations))
	}

	_, err := server.BatchReportAllocationLifecycle(context.Background(), &controlnodev1.BatchReportAllocationLifecycleRequest{
		NodeID: "node-a",
		Observations: []*controlnodev1.AllocationLifecycleObservation{
			{AllocationID: "alloc-1", State: commonv1.AllocationLifecycleState_ALLOCATION_LIFECYCLE_STATE_ACTIVE, ObservedAt: timestamppb.New(now)},
			{AllocationID: "alloc-1", State: commonv1.AllocationLifecycleState_ALLOCATION_LIFECYCLE_STATE_ACTIVE, ObservedAt: timestamppb.New(now)},
		},
	})
	if grpcstatus.Code(err) != codes.InvalidArgument {
		t.Fatalf("duplicate allocation error = %v, want InvalidArgument", err)
	}
	if allocations.calls != 1 {
		t.Fatalf("allocation control calls after invalid batch = %d, want 1", allocations.calls)
	}

	for _, state := range []commonv1.AllocationLifecycleState{
		commonv1.AllocationLifecycleState_ALLOCATION_LIFECYCLE_STATE_UNSPECIFIED,
		commonv1.AllocationLifecycleState_ALLOCATION_LIFECYCLE_STATE_BOUND,
		commonv1.AllocationLifecycleState_ALLOCATION_LIFECYCLE_STATE_RELEASING,
		commonv1.AllocationLifecycleState_ALLOCATION_LIFECYCLE_STATE_RELEASED,
		commonv1.AllocationLifecycleState(999),
	} {
		_, err := server.BatchReportAllocationLifecycle(context.Background(), &controlnodev1.BatchReportAllocationLifecycleRequest{
			NodeID: "node-a",
			Observations: []*controlnodev1.AllocationLifecycleObservation{{
				AllocationID: "alloc-1", State: state, ObservedAt: timestamppb.New(now),
			}},
		})
		if grpcstatus.Code(err) != codes.InvalidArgument || allocations.calls != 1 {
			t.Fatalf("report state %v: error = %v, allocation control calls = %d", state, err, allocations.calls)
		}
	}

	_, err = server.BatchReportAllocationLifecycle(context.Background(), &controlnodev1.BatchReportAllocationLifecycleRequest{
		NodeID: "node-a",
		Observations: []*controlnodev1.AllocationLifecycleObservation{{
			AllocationID:   "alloc-1",
			State:          commonv1.AllocationLifecycleState_ALLOCATION_LIFECYCLE_STATE_ACTIVE,
			DiagnosticCode: commonv1.WorkloadDiagnosticCode(999),
			ObservedAt:     timestamppb.New(now),
		}},
	})
	if grpcstatus.Code(err) != codes.InvalidArgument {
		t.Fatalf("unknown diagnostic code error = %v, want InvalidArgument", err)
	}
	if allocations.calls != 1 {
		t.Fatalf("allocation control calls after unknown diagnostic code = %d, want 1", allocations.calls)
	}

	_, err = server.BatchReportAllocationLifecycle(context.Background(), &controlnodev1.BatchReportAllocationLifecycleRequest{
		NodeID: "node-a",
		Observations: []*controlnodev1.AllocationLifecycleObservation{{
			AllocationID: "alloc-1",
			State:        commonv1.AllocationLifecycleState_ALLOCATION_LIFECYCLE_STATE_ACTIVE,
		}},
	})
	if grpcstatus.Code(err) != codes.InvalidArgument {
		t.Fatalf("missing observed_at error = %v, want InvalidArgument", err)
	}

	_, err = server.BatchReportAllocationLifecycle(context.Background(), &controlnodev1.BatchReportAllocationLifecycleRequest{
		NodeID: "node-a",
		Observations: []*controlnodev1.AllocationLifecycleObservation{{
			AllocationID: "alloc-1",
			State:        commonv1.AllocationLifecycleState_ALLOCATION_LIFECYCLE_STATE_ACTIVE,
			ObservedAt:   timestamppb.New(now),
			ExitCode:     func() *int32 { value := int32(0); return &value }(),
		}},
	})
	if grpcstatus.Code(err) != codes.InvalidArgument {
		t.Fatalf("active terminal facts error = %v, want InvalidArgument", err)
	}

	_, err = server.BatchReportAllocationLifecycle(context.Background(), &controlnodev1.BatchReportAllocationLifecycleRequest{
		NodeID:       "node-unknown",
		Observations: observations,
	})
	if grpcstatus.Code(err) != codes.PermissionDenied {
		t.Fatalf("invalid auth error = %v, want PermissionDenied", err)
	}
	if allocations.calls != 1 {
		t.Fatalf("allocation control calls after invalid auth = %d, want 1", allocations.calls)
	}

	allocations.lifecycleErr = grpcstatus.Error(codes.Aborted, "report transaction failed")
	response, err := server.BatchReportAllocationLifecycle(context.Background(), &controlnodev1.BatchReportAllocationLifecycleRequest{
		NodeID: "node-a", Observations: observations,
	})
	if err != allocations.lifecycleErr || response != nil {
		t.Fatalf("failed lifecycle report returned response %v, error %v", response, err)
	}
}

func TestMemoryNodeStoreRejectsIdentityBeforeAdmission(t *testing.T) {
	now := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	_, err := controldtest.NewMemoryNodeStore().Report(context.Background(), nodekernel.ReportParams{
		NodeID: "node-unknown", Summary: controldtest.ReadySummary(now), Now: now,
	})
	if grpcstatus.Code(err) != codes.PermissionDenied {
		t.Fatalf("PublishNodeSnapshot() error = %v, want PermissionDenied", err)
	}
}

func TestBatchReportAllocationCapabilityConditionsIsAuthenticatedAndConditionOnly(t *testing.T) {
	now := time.Date(2026, 8, 9, 12, 0, 0, 0, time.UTC)
	nodeStore := controldtest.NewMemoryNodeStore()
	nodeStore.Admit("node-a", now)
	if _, err := nodeStore.Report(context.Background(), nodekernel.ReportParams{NodeID: "node-a", Summary: controldtest.ReadySummary(now), Now: now}); err != nil {
		t.Fatal(err)
	}
	allocations := &fakeAllocationControl{}
	server := New(Dependencies{Now: func() time.Time { return now }, NodeStore: nodeStore, Allocations: allocations})
	report := validCapabilityConditionReport(now)
	if _, err := server.BatchReportAllocationCapabilityConditions(context.Background(), &controlnodev1.BatchReportAllocationCapabilityConditionsRequest{
		NodeID: "node-a", Reports: []*controlnodev1.AllocationCapabilityConditionReport{report},
	}); err != nil {
		t.Fatal(err)
	}
	if allocations.conditionCalls != 1 || allocations.conditionNodeID != "node-a" || len(allocations.conditionReports) != 1 {
		t.Fatalf("condition forwarding = calls:%d node:%q reports:%d", allocations.conditionCalls, allocations.conditionNodeID, len(allocations.conditionReports))
	}
	if allocations.calls != 0 {
		t.Fatalf("condition reporting invoked lifecycle observation path %d time(s)", allocations.calls)
	}

	duplicate := []*controlnodev1.AllocationCapabilityConditionReport{report, report}
	_, err := server.BatchReportAllocationCapabilityConditions(context.Background(), &controlnodev1.BatchReportAllocationCapabilityConditionsRequest{
		NodeID: "node-a", Reports: duplicate,
	})
	if grpcstatus.Code(err) != codes.InvalidArgument || allocations.conditionCalls != 1 {
		t.Fatalf("duplicate condition report error=%v calls=%d", err, allocations.conditionCalls)
	}
	_, err = server.BatchReportAllocationCapabilityConditions(context.Background(), &controlnodev1.BatchReportAllocationCapabilityConditionsRequest{
		NodeID: "node-unknown", Reports: []*controlnodev1.AllocationCapabilityConditionReport{report},
	})
	if grpcstatus.Code(err) != codes.PermissionDenied || allocations.conditionCalls != 1 {
		t.Fatalf("unauthenticated condition report error=%v calls=%d", err, allocations.conditionCalls)
	}
}

func TestAllocationReportBatchLimits(t *testing.T) {
	now := time.Now()
	nodeStore := controldtest.NewMemoryNodeStore()
	nodeStore.Admit("node-a", now)
	allocations := &fakeAllocationControl{}
	server := New(Dependencies{Now: func() time.Time { return now }, NodeStore: nodeStore, Allocations: allocations})
	lifecycle := &controlnodev1.BatchReportAllocationLifecycleRequest{NodeID: "node-a"}
	conditions := &controlnodev1.BatchReportAllocationCapabilityConditionsRequest{NodeID: "node-a"}
	for i := range 256 {
		id := strconv.Itoa(i)
		lifecycle.Observations = append(lifecycle.Observations, &controlnodev1.AllocationLifecycleObservation{
			AllocationID: id, State: commonv1.AllocationLifecycleState_ALLOCATION_LIFECYCLE_STATE_STARTING, ObservedAt: timestamppb.New(now),
		})
		report := validCapabilityConditionReport(now)
		report.AllocationID = id
		conditions.Reports = append(conditions.Reports, report)
	}
	if _, err := server.BatchReportAllocationLifecycle(t.Context(), lifecycle); err != nil {
		t.Fatalf("report 256 lifecycles: %v", err)
	}
	if _, err := server.BatchReportAllocationCapabilityConditions(t.Context(), conditions); err != nil {
		t.Fatalf("report 256 conditions: %v", err)
	}
	// The request limit is checked before individual items or persistence.
	lifecycle.Observations = append(lifecycle.Observations, nil)
	conditions.Reports = append(conditions.Reports, nil)
	_, err := server.BatchReportAllocationLifecycle(t.Context(), lifecycle)
	if grpcstatus.Convert(err).Message() != "allocation lifecycle batch exceeds limit 256" || grpcstatus.Code(err) != codes.InvalidArgument || allocations.calls != 1 {
		t.Fatalf("report 257 lifecycles: error = %v, store calls = %d", err, allocations.calls)
	}
	_, err = server.BatchReportAllocationCapabilityConditions(t.Context(), conditions)
	if grpcstatus.Convert(err).Message() != "allocation capability condition batch exceeds limit 256" || grpcstatus.Code(err) != codes.InvalidArgument || allocations.conditionCalls != 1 {
		t.Fatalf("report 257 conditions: error = %v, store calls = %d", err, allocations.conditionCalls)
	}
}

func validCapabilityConditionReport(now time.Time) *controlnodev1.AllocationCapabilityConditionReport {
	key := capabilitycontract.ExtensionKey("example.com/accelerator", "v1")
	return &controlnodev1.AllocationCapabilityConditionReport{
		AllocationID: "allocation-a",
		ConditionSet: &capabilityv1.CapabilityConditionSet{ObservedAt: timestamppb.New(now), Conditions: []*capabilityv1.CapabilityCondition{{
			Key: key, State: capabilityv1.CapabilityConditionState_CAPABILITY_CONDITION_STATE_HEALTHY,
			ReasonCode: capabilityv1.CapabilityReasonCode_CAPABILITY_REASON_CODE_AVAILABLE,
		}}},
	}
}

func TestReportTunnelSessionStatusRequiresNodeAuth(t *testing.T) {
	now := time.Now().UTC()
	nodeStore := controldtest.NewMemoryNodeStore()
	nodeStore.Admit("node-a", now)
	if _, err := nodeStore.Report(context.Background(), nodekernel.ReportParams{
		NodeID:     "node-a",
		NodeTarget: "127.0.0.1:25000",
		Summary:    controldtest.ReadySummary(now),
		Now:        now,
	}); err != nil {
		t.Fatalf("report node: %v", err)
	}
	tunnels := &fakeTunnelControl{}
	server := New(Dependencies{
		Now:       func() time.Time { return now },
		NodeStore: nodeStore,
		Tunnels:   tunnels,
	})

	_, err := server.ReportTunnelSessionStatus(context.Background(), &controlnodev1.ReportTunnelSessionStatusRequest{
		NodeID:    "node-unknown",
		SessionID: "tun-1",
		Status:    tunnelv1.TunnelSessionStatus_TUNNEL_SESSION_STATUS_RUNNING,
	})
	if grpcstatus.Code(err) != codes.PermissionDenied {
		t.Fatalf("ReportTunnelSessionStatus error = %v, want PermissionDenied", err)
	}
	if tunnels.reportCalled {
		t.Fatal("tunnel status reporter was called despite invalid node auth")
	}

	if _, err := server.ReportTunnelSessionStatus(context.Background(), &controlnodev1.ReportTunnelSessionStatusRequest{
		NodeID:    "node-a",
		SessionID: "tun-1",
		Status:    tunnelv1.TunnelSessionStatus_TUNNEL_SESSION_STATUS_RUNNING,
	}); err != nil {
		t.Fatalf("ReportTunnelSessionStatus with valid node auth: %v", err)
	}
	if !tunnels.reportCalled || tunnels.nodeID != "node-a" || tunnels.sessionID != "tun-1" {
		t.Fatalf("report call = called:%t node:%q session:%q", tunnels.reportCalled, tunnels.nodeID, tunnels.sessionID)
	}
	tunnels.returnedStatus = tunnelv1.TunnelSessionStatus_TUNNEL_SESSION_STATUS_REVOKED
	_, err = server.ReportTunnelSessionStatus(context.Background(), &controlnodev1.ReportTunnelSessionStatusRequest{
		NodeID:    "node-a",
		SessionID: "tun-1",
		Status:    tunnelv1.TunnelSessionStatus_TUNNEL_SESSION_STATUS_RUNNING,
	})
	if grpcstatus.Code(err) != codes.FailedPrecondition {
		t.Fatalf("late tunnel readiness after revoke = %v, want FailedPrecondition", err)
	}
}

type fakeTunnelControl struct {
	reportCalled   bool
	nodeID         string
	sessionID      string
	returnedStatus tunnelv1.TunnelSessionStatus
}

type fakeAllocationControl struct {
	lifecycleErr     error
	calls            int
	nodeID           string
	observations     []*controlnodev1.AllocationLifecycleObservation
	conditionCalls   int
	conditionNodeID  string
	conditionReports []*controlnodev1.AllocationCapabilityConditionReport
}

func (f *fakeAllocationControl) BatchReportAllocationLifecycle(_ context.Context, nodeID string, observations []*controlnodev1.AllocationLifecycleObservation, _ time.Time) error {
	f.calls++
	f.nodeID = nodeID
	f.observations = append([]*controlnodev1.AllocationLifecycleObservation(nil), observations...)
	return f.lifecycleErr
}

func (f *fakeAllocationControl) BatchReportAllocationCapabilityConditions(_ context.Context, nodeID string, reports []*controlnodev1.AllocationCapabilityConditionReport, _ time.Time) error {
	f.conditionCalls++
	f.conditionNodeID = nodeID
	f.conditionReports = append([]*controlnodev1.AllocationCapabilityConditionReport(nil), reports...)
	return nil
}

func (f *fakeAllocationControl) WatchAllocationAccessGrants(context.Context, string, int64, time.Time) ([]*accessgrantkernel.Record, int64, error) {
	return nil, 0, nil
}

func (f *fakeTunnelControl) WatchNode(ctx context.Context, nodeID string, afterRevision int64, now time.Time) ([]*controlnodev1.NodeTunnelSession, int64, error) {
	_ = ctx
	_ = nodeID
	_ = afterRevision
	_ = now
	return nil, 0, nil
}

func (f *fakeTunnelControl) ReportStatus(ctx context.Context, nodeID, sessionID string, status tunnelv1.TunnelSessionStatus, reason, boundAddr string, now time.Time) (*tunnelv1.TunnelSession, error) {
	_ = ctx
	_ = status
	_ = reason
	_ = boundAddr
	_ = now
	f.reportCalled = true
	f.nodeID = nodeID
	f.sessionID = sessionID
	if f.returnedStatus != tunnelv1.TunnelSessionStatus_TUNNEL_SESSION_STATUS_UNSPECIFIED {
		status = f.returnedStatus
	}
	return &tunnelv1.TunnelSession{SessionID: sessionID, Status: status}, nil
}
