package axernsdk

import (
	"context"
	"errors"
	"testing"

	runv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/run/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type outputRunServer struct {
	runv1.UnimplementedRunControlServer
}

func (s outputRunServer) GetRun(_ context.Context, request *runv1.GetRunRequest) (*runv1.GetRunResponse, error) {
	if request.GetRunID() != "run-bound" {
		return nil, status.Error(codes.NotFound, "run missing")
	}
	return &runv1.GetRunResponse{Run: &runv1.Run{ID: "run-bound", AllocationID: "alloc-output"}}, nil
}

func TestRPCErrorReportsOnlyResolvedAllocation(t *testing.T) {
	client := workspaceClient(t, func(server *grpc.Server) {
		runv1.RegisterRunControlServer(server, outputRunServer{})
	})
	check := func(err error, operation, allocationID string, code codes.Code) {
		t.Helper()
		var rpcErr *RPCError
		if !errors.As(err, &rpcErr) || rpcErr.Operation != operation || rpcErr.AllocationID != allocationID || rpcErr.Code != code {
			t.Errorf("got %v, want %s for allocation %q (%s)", err, operation, allocationID, code)
		}
	}
	ctx := t.Context()

	_, err := client.GetRun(ctx, "run-missing")
	check(err, "get run", "", codes.NotFound)
	_, err = client.GetEnvironment(ctx, "env-missing")
	check(err, "get environment", "", codes.Unimplemented)
	check(client.CancelRun(ctx, "run-missing"), "cancel run", "", codes.Unimplemented)
	_, err = client.ReadRunOutput(ctx, "run-missing", RunOutputOptions{})
	check(err, "get run output", "", codes.NotFound)

	output, err := client.ReadRunOutput(ctx, "run-bound", RunOutputOptions{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = output.Recv()
	check(err, "read run output", "alloc-output", codes.Unimplemented)

	// Closing the transport fails stream creation before the first receive.
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = client.WatchRun(ctx, "run-bound", 0)
	check(err, "watch run", "", codes.Canceled)
}
