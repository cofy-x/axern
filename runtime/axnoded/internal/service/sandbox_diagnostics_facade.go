package service

import (
	"context"

	"github.com/cofy-x/axern/runtime/axnoded/internal/service/sandboxaccess"
)

func (h *sandboxService) SandboxCapabilityStatus(ctx context.Context, containerID string) (sandboxaccess.SandboxCapabilityStatus, error) {
	return h.sandboxAccessor().SandboxCapabilityStatus(ctx, containerID)
}

func (h *sandboxService) SandboxdDiagnostics(ctx context.Context, id string, full bool) (sandboxaccess.SandboxdDiagnostics, error) {
	return h.sandboxAccessor().SandboxdDiagnostics(ctx, id, full)
}
