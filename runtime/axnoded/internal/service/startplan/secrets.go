package startplan

import (
	"fmt"
	"path"
	"strings"

	"github.com/cofy-x/axern/internal/proto/mounttarget"
	runtime "github.com/cofy-x/axern/runtime/axnoded/internal/apipb/v1"
)

// MaterializeResolvedSecretFiles projects files from private node-owned storage.
// Allocation lifecycle cleanup owns their retirement after runtime absence.
func MaterializeResolvedSecretFiles(rootDir string, request *runtime.StartRequest) ([]*runtime.Mount, func() error, error) {
	if request == nil || len(request.GetSecretFiles()) == 0 {
		return nil, nil, nil
	}
	if strings.TrimSpace(request.GetAllocationID()) == "" {
		return nil, nil, fmt.Errorf("allocation ID is required for secret files")
	}
	seenTargets := make(map[string]struct{}, len(request.GetSecretFiles()))
	for _, item := range request.GetSecretFiles() {
		if item == nil {
			return nil, nil, fmt.Errorf("resolved secret file is required")
		}
		rawTarget := strings.TrimSpace(item.Path)
		target := path.Clean(rawTarget)
		if rawTarget == "" || target == "/" || !strings.HasPrefix(target, "/") || hasParentPathElement(rawTarget) {
			return nil, nil, fmt.Errorf("resolved secret file path %q must be an absolute container path below /", rawTarget)
		}
		if mounttarget.ProtectedForSecretFile(target) {
			return nil, nil, fmt.Errorf("resolved secret file path %q overlaps a protected runtime path", target)
		}
		if item.GetMode() > 0o777 || item.GetMode()&0o222 != 0 {
			return nil, nil, fmt.Errorf("resolved secret file %q mode must be read-only permissions within 0777", target)
		}
		for existing := range seenTargets {
			if mounttarget.Overlaps(target, existing) {
				return nil, nil, fmt.Errorf("resolved secret file path %q overlaps path %q", target, existing)
			}
		}
		seenTargets[target] = struct{}{}
	}
	return materializeSecretStorage(rootDir, request)
}

// CleanupResolvedSecretFiles removes the allocation-owned host files backing
// secret bind mounts. Call it only after the runtime has released those mounts.
func CleanupResolvedSecretFiles(rootDir, allocationID string) error {
	if strings.TrimSpace(allocationID) == "" {
		return nil
	}
	return cleanupSecretStorage(rootDir, allocationID)
}
