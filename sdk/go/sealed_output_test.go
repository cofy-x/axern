package axernsdk

import (
	"context"
	"errors"
	"io"
	"testing"

	runv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/run/v1"
	nodev1 "github.com/cofy-x/axern/sdk/go/gen/axern/node/sandbox/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type sealedOutputServer struct {
	runv1.UnimplementedRunControlServer
	nodev1.UnimplementedNodeSandboxServer
	runLookups int
}

func (s *sealedOutputServer) GetRun(context.Context, *runv1.GetRunRequest) (*runv1.GetRunResponse, error) {
	s.runLookups++
	return &runv1.GetRunResponse{Run: &runv1.Run{AllocationID: "alloc-a"}}, nil
}

func (s *sealedOutputServer) GetSealedOutputManifest(_ context.Context, req *nodev1.GetSealedOutputManifestRequest) (*nodev1.GetSealedOutputManifestResponse, error) {
	if req.GetAllocationID() != "alloc-a" {
		return nil, status.Error(codes.InvalidArgument, "unexpected allocation")
	}
	return &nodev1.GetSealedOutputManifestResponse{Outputs: []*nodev1.SealedOutput{
		{OutputID: "out-a", Status: nodev1.SealedOutputStatus_SEALED_OUTPUT_STATUS_AVAILABLE},
	}}, nil
}

func (s *sealedOutputServer) DownloadSealedOutput(req *nodev1.DownloadSealedOutputRequest, stream nodev1.NodeSandbox_DownloadSealedOutputServer) error {
	if req.GetAllocationID() != "alloc-a" || req.GetOutputID() != "out-a" {
		return status.Error(codes.InvalidArgument, "unexpected output target")
	}
	return status.Error(codes.Unavailable, "retained output unavailable")
}

func TestDownloadSealedOutputBindsManifestAndStreamToOneAllocation(t *testing.T) {
	fake := &sealedOutputServer{}
	client := workspaceClient(t, func(server *grpc.Server) {
		runv1.RegisterRunControlServer(server, fake)
		nodev1.RegisterNodeSandboxServer(server, fake)
	})
	err := client.DownloadSealedOutput(t.Context(), "run-a", "out-a", 0, io.Discard)
	var rpcErr *RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != codes.Unavailable || rpcErr.AllocationID != "alloc-a" {
		t.Errorf("download error = %v, want Unavailable for alloc-a", err)
	}
	if fake.runLookups != 1 {
		t.Errorf("got %d Run lookups, want one", fake.runLookups)
	}
}
