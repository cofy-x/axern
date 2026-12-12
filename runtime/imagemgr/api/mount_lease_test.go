package api

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/cofy-x/axern/runtime/imagemgr/internal/mountstore"
	"github.com/cofy-x/axern/runtime/imagemgr/oci"
)

func TestValidateOwnerRequiresReconcileScope(t *testing.T) {
	if err := validateOwner(""); err == nil {
		t.Fatal("validateOwner() allowed an ownerless durable lease")
	}
	if err := validateOwner("axnoded"); err != nil {
		t.Fatalf("validateOwner() rejected a valid owner: %v", err)
	}
}

func TestReleaseScanCannotDeleteRetainedLease(t *testing.T) {
	worker := mustNewHttpWorker(t)
	record := &mountstore.Record{CacheKey: "image:a", ImageURL: "image:a", MountType: string(MountTypeOCI), MountPoint: "/mnt/a"}
	if _, err := worker.mountStore.Acquire(record, "lease", "axnoded"); err != nil {
		t.Fatal(err)
	}
	if err := worker.mountStore.BeginRelease("lease"); err != nil {
		t.Fatal(err)
	}
	candidates, err := worker.mountStore.ListReleasing()
	if err != nil || len(candidates) != 1 {
		t.Fatalf("candidates=%v err=%v", candidates, err)
	}
	if err := worker.mountStore.RetainLease("lease", "axnoded"); err != nil {
		t.Fatal(err)
	}
	if err := worker.releaseLease(t.Context(), candidates[0], true); err != nil {
		t.Fatal(err)
	}
	lease, err := worker.mountStore.GetLease("lease")
	if err != nil || lease == nil || lease.Releasing {
		t.Fatalf("retained lease=%v err=%v", lease, err)
	}
}

func TestReleaseRetryDropsOnlyRetiringSharedLease(t *testing.T) {
	worker := mustNewHttpWorker(t)
	record := &mountstore.Record{CacheKey: "image:a", ImageURL: "image:a", MountType: string(MountTypeOCI), MountPoint: "/mnt/a"}
	for _, id := range []string{"retiring", "active"} {
		if _, err := worker.mountStore.Acquire(record, id, "axnoded"); err != nil {
			t.Fatal(err)
		}
	}
	if err := worker.mountStore.BeginRelease("retiring"); err != nil {
		t.Fatal(err)
	}
	worker.reconcileReleasingMounts(t.Context())
	if lease, err := worker.mountStore.GetLease("retiring"); err != nil || lease != nil {
		t.Fatalf("retiring lease=%v err=%v", lease, err)
	}
	if lease, err := worker.mountStore.GetLease("active"); err != nil || lease == nil {
		t.Fatalf("active lease=%v err=%v", lease, err)
	}
}

func TestReleaseRetryPreservesUnknownFormatWithoutMutation(t *testing.T) {
	worker := mustNewHttpWorker(t)
	// An unsupported backend fails deterministically without kernel side effects.
	record := &mountstore.Record{CacheKey: "invalid", MountType: "invalid", MountPoint: "/mnt/invalid"}
	if _, err := worker.mountStore.Acquire(record, "lease", "axnoded"); err != nil {
		t.Fatal(err)
	}
	if err := worker.mountStore.BeginRelease("lease"); err != nil {
		t.Fatal(err)
	}
	worker.reconcileReleasingMounts(t.Context())
	lease, err := worker.mountStore.GetLease("lease")
	if err != nil || lease == nil || !lease.Releasing || lease.Attempts != 1 {
		t.Fatalf("release retry diagnostics = %+v, err=%v", lease, err)
	}
}

func TestFinalUnmountFailureIsRetriedByReconciliation(t *testing.T) {
	worker := mustNewHttpWorker(t)
	root := t.TempDir()
	manager, err := oci.NewManager(root)
	if err != nil {
		t.Fatal(err)
	}
	worker.ociMgr = manager
	record := &mountstore.Record{CacheKey: "image:a", ImageURL: "image:a", MountType: string(MountTypeOCI), MountPoint: "/mnt/a"}
	for _, id := range []string{"lease-1", "lease-2"} {
		if _, err := worker.mountStore.Acquire(record, id, "test"); err != nil {
			t.Fatal(err)
		}
	}
	// Suspend the backing OCI store. A non-final release can still succeed,
	// but the last lease must stay until the manager confirms unmount.
	if err := manager.Close(); err != nil {
		t.Fatal(err)
	}
	if err := worker.UnmountOCI(t.Context(), &OCIUmountRequest{LeaseID: "lease-1"}); err != nil {
		t.Fatal(err)
	}
	if err := worker.UnmountOCI(t.Context(), &OCIUmountRequest{LeaseID: "lease-2"}); err == nil {
		t.Fatal("final unmount succeeded with the OCI store closed")
	}
	lease, err := worker.mountStore.GetLease("lease-2")
	if err != nil || lease == nil || !lease.Releasing || lease.Attempts != 1 || lease.LastError == "" {
		t.Fatalf("durable releasing lease = %+v, %v", lease, err)
	}
	manager, err = oci.NewManager(root)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	worker.ociMgr = manager
	worker.reconcileReleasingMounts(t.Context())
	if lease, err := worker.mountStore.GetLease("lease-2"); err != nil || lease != nil {
		t.Fatalf("lease after retry = %+v, %v", lease, err)
	}
	if mount, err := worker.mountStore.GetMount(record.CacheKey); err != nil || mount != nil {
		t.Fatalf("mount after retry = %+v, %v", mount, err)
	}
}

func TestReconcileMountLeasesRemovesOnlyStaleOwnerLeases(t *testing.T) {
	worker := mustNewHttpWorker(t)
	record := &mountstore.Record{CacheKey: "image:a", ImageURL: "image:a", MountType: string(MountTypeOCI), MountPoint: "/mnt/a"}
	for _, item := range []struct{ id, owner string }{{"keep", "axnoded"}, {"stale", "axnoded"}, {"other", "operator"}} {
		if _, err := worker.mountStore.Acquire(record, item.id, item.owner); err != nil {
			t.Fatal(err)
		}
	}
	if err := worker.mountStore.BeginRelease("keep"); err != nil {
		t.Fatal(err)
	}
	resp, err := worker.ReconcileMountLeases(context.Background(), &ReconcileMountLeasesRequest{Owner: "axnoded", LeaseIDs: []string{"keep"}})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Retained != 1 || resp.Releasing != 1 {
		t.Fatalf("response = %+v", resp)
	}
	if lease, _ := worker.mountStore.GetLease("stale"); lease != nil {
		t.Fatal("stale owner lease remains")
	}
	if lease, _ := worker.mountStore.GetLease("other"); lease == nil {
		t.Fatal("other owner lease was removed")
	}
	if lease, _ := worker.mountStore.GetLease("keep"); lease == nil || lease.Releasing {
		t.Fatalf("desired lease release intent was not cancelled: %+v", lease)
	}
}

func TestReconcileRevalidatesScannedLeaseBindings(t *testing.T) {
	worker := mustNewHttpWorker(t)
	acquire := func(id, owner, key string) {
		t.Helper()
		record := &mountstore.Record{CacheKey: key, ImageURL: key, MountType: string(MountTypeOCI), MountPoint: "/mnt/" + key}
		if _, err := worker.mountStore.Acquire(record, id, owner); err != nil {
			t.Fatal(err)
		}
	}
	// Lease IDs are scanned in order. Hold the first mount until reconciliation
	// has loaded the desired and stale candidates from the same snapshot.
	for _, id := range []string{"a", "desired", "gone", "stale"} {
		acquire(id, "node", id)
	}
	unlock := worker.lockMount("a")
	type reconcileResult struct {
		response *ReconcileMountLeasesResponse
		err      error
	}
	done := make(chan reconcileResult, 1)
	go func() {
		response, err := worker.ReconcileMountLeases(t.Context(), &ReconcileMountLeasesRequest{Owner: "node", LeaseIDs: []string{"a", "desired", "gone"}})
		done <- reconcileResult{response, err}
	}()
	t.Cleanup(func() {
		if unlock != nil {
			unlock()
			<-done
		}
	})
	deadline := time.Now().Add(5 * time.Second)
	for {
		worker.mountLocksMu.Lock()
		waiting := worker.mountLocks["a"].refs == 2
		worker.mountLocksMu.Unlock()
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("reconciliation did not reach the first mount")
		}
		time.Sleep(time.Millisecond)
	}
	for _, id := range []string{"desired", "gone", "stale"} {
		if err := worker.mountStore.ReleaseLease(id, true); err != nil {
			t.Fatal(err)
		}
	}
	acquire("desired", "node", "replacement")
	if err := worker.mountStore.BeginRelease("desired"); err != nil {
		t.Fatal(err)
	}
	acquire("stale", "different-owner", "stale")
	acquire("other-consumer", "different-owner", "stale")
	unlock()
	unlock = nil
	result := <-done
	if result.err == nil || !strings.Contains(result.err.Error(), "retain desired lease desired") || !strings.Contains(result.err.Error(), "release stale lease stale") {
		t.Fatalf("expected both changed bindings to be reported, got %v", result.err)
	}
	// An already absent desired lease still reconciles idempotently.
	if result.response.Retained != 2 || result.response.Releasing != 1 {
		t.Fatalf("unexpected reconciliation counts: %+v", result.response)
	}
	desired, err := worker.mountStore.GetLease("desired")
	if err != nil || desired == nil || !desired.Releasing || desired.MountKey != "replacement" {
		t.Fatalf("desired replacement was changed: %+v, %v", desired, err)
	}
	stale, err := worker.mountStore.GetLease("stale")
	if err != nil || stale == nil || stale.Releasing || stale.Owner != "different-owner" {
		t.Fatalf("stale replacement was changed: %+v, %v", stale, err)
	}
}

func TestOCIInventoryRejectsInvalidLeaseResources(t *testing.T) {
	worker := mustNewHttpWorker(t)
	record := &mountstore.Record{CacheKey: "invalid:a", MountType: "invalid", MountPoint: "/mnt/invalid"}
	if _, err := worker.mountStore.Acquire(record, "invalid-lease", "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := worker.ListMountedOCIDetails(); err == nil {
		t.Fatal("unsupported persisted mount type must be rejected")
	}
	if _, err := worker.ListMountedOCIImages(); err == nil {
		t.Fatal("unsupported persisted mount type must be rejected")
	}
}
