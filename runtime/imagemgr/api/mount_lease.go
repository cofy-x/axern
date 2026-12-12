package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cofy-x/axern/runtime/imagemgr/internal/mountstore"
)

func (w *HttpWorker) ReconcileMountLeases(ctx context.Context, req *ReconcileMountLeasesRequest) (*ReconcileMountLeasesResponse, error) {
	if w.mountStore == nil {
		return nil, fmt.Errorf("mount store is not initialized")
	}
	owner := req.Owner
	if owner == "" {
		return nil, fmt.Errorf("owner is required")
	}
	if err := validateOwner(owner); err != nil {
		return nil, err
	}
	desired := make(map[string]struct{}, len(req.LeaseIDs))
	for _, leaseID := range req.LeaseIDs {
		if err := validateLeaseID(leaseID); err != nil {
			return nil, err
		}
		desired[leaseID] = struct{}{}
	}
	leases, err := w.mountStore.ListLeases()
	if err != nil {
		return nil, err
	}
	response := &ReconcileMountLeasesResponse{}
	var reconcileErr error
	for _, lease := range leases {
		if lease.Owner != owner {
			continue
		}
		if _, ok := desired[lease.ID]; ok {
			err := w.withCurrentLease(lease, func(current *mountstore.Lease, _ *mountstore.Record) error {
				return w.mountStore.RetainLease(current.ID, owner)
			})
			if err != nil {
				reconcileErr = errors.Join(reconcileErr, fmt.Errorf("retain desired lease %s: %w", lease.ID, err))
				continue
			}
			response.Retained++
			continue
		}
		response.Releasing++
		if err := w.releaseLease(ctx, lease, false); err != nil {
			reconcileErr = errors.Join(reconcileErr, fmt.Errorf("release stale lease %s: %w", lease.ID, err))
		}
	}
	return response, reconcileErr
}

func validateLeaseID(leaseID string) error {
	trimmed := strings.TrimSpace(leaseID)
	if trimmed == "" {
		return fmt.Errorf("lease_id is required")
	}
	if trimmed != leaseID {
		return fmt.Errorf("lease_id must not have surrounding whitespace")
	}
	if len(leaseID) > 256 {
		return fmt.Errorf("lease_id exceeds 256 bytes")
	}
	return nil
}

func validateOwner(owner string) error {
	if owner == "" {
		return fmt.Errorf("owner is required")
	}
	if strings.TrimSpace(owner) != owner {
		return fmt.Errorf("owner must not have surrounding whitespace")
	}
	if len(owner) > 128 {
		return fmt.Errorf("owner exceeds 128 bytes")
	}
	return nil
}

func (w *HttpWorker) lockMount(key string) func() {
	w.mountLocksMu.Lock()
	entry := w.mountLocks[key]
	if entry == nil {
		entry = &mountLock{}
		w.mountLocks[key] = entry
	}
	entry.refs++
	w.mountLocksMu.Unlock()

	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		w.mountLocksMu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(w.mountLocks, key)
		}
		w.mountLocksMu.Unlock()
	}
}

func (w *HttpWorker) existingLease(leaseID string) (*mountstore.Lease, *mountstore.Record, error) {
	lease, err := w.mountStore.GetLease(leaseID)
	if err != nil || lease == nil {
		return lease, nil, err
	}
	record, err := w.mountStore.GetMount(lease.MountKey)
	if err != nil {
		return nil, nil, err
	}
	if record == nil {
		return nil, nil, fmt.Errorf("lease %q references missing mount %q", leaseID, lease.MountKey)
	}
	return lease, record, nil
}

// withCurrentLease serializes changes with acquisition of the observed mount.
// A lease ID may already have been released and acquired by a different owner
// or for a different mount since the caller read it.
func (w *HttpWorker) withCurrentLease(candidate mountstore.Lease, apply func(*mountstore.Lease, *mountstore.Record) error) error {
	unlock := w.lockMount(candidate.MountKey)
	defer unlock()
	lease, record, err := w.existingLease(candidate.ID)
	if err != nil || lease == nil {
		return err
	}
	if lease.Owner != candidate.Owner {
		return fmt.Errorf("lease %q is owned by %q", lease.ID, lease.Owner)
	}
	if lease.MountKey != candidate.MountKey {
		return fmt.Errorf("lease %q now owns mount %q", lease.ID, lease.MountKey)
	}
	if err := w.validateMountType(record); err != nil {
		return err
	}
	return apply(lease, record)
}

func (w *HttpWorker) releaseLease(ctx context.Context, candidate mountstore.Lease, onlyIfReleasing bool) error {
	if !onlyIfReleasing {
		if err := validateLeaseID(candidate.ID); err != nil {
			return err
		}
	}
	return w.withCurrentLease(candidate, func(lease *mountstore.Lease, record *mountstore.Record) error {
		if onlyIfReleasing && !lease.Releasing {
			return nil
		}
		count, err := w.mountStore.LeaseCount(lease.MountKey)
		if err != nil {
			return err
		}
		if count > 1 {
			return w.mountStore.ReleaseLease(lease.ID, false)
		}
		if err := w.mountStore.BeginRelease(lease.ID); err != nil {
			return err
		}
		if err := w.unmountResource(ctx, record); err != nil {
			_ = w.mountStore.RecordReleaseFailure(lease.ID, err)
			return err
		}
		return w.mountStore.ReleaseLease(lease.ID, true)
	})
}

func (w *HttpWorker) runMountReleaseReconciler(ctx context.Context) {
	w.reconcileReleasingMounts(ctx)
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.reconcileReleasingMounts(ctx)
		}
	}
}

func (w *HttpWorker) reconcileReleasingMounts(ctx context.Context) {
	leases, err := w.mountStore.ListReleasing()
	if err != nil {
		return
	}
	for _, candidate := range leases {
		if err := ctx.Err(); err != nil {
			return
		}
		_ = w.releaseLease(ctx, candidate, true)
	}
}
