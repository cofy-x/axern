package tunnelrelay

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tunnelv1 "github.com/cofy-x/axern/sdk/go/gen/axern/tunnel/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestRunConnectorRejectsUnknownProxyModeBeforeConnecting(t *testing.T) {
	err := RunConnector(context.Background(), ConnectorConfig{ProxyMode: "tunnel"})
	if err == nil || !strings.Contains(err.Error(), "proxy mode") {
		t.Fatalf("RunConnector() error = %v", err)
	}
}

type disconnectRelay struct {
	tunnelv1.UnimplementedTunnelRelayServer
	firstError error
	openLocal  bool
	calls      atomic.Int32
}

func (r *disconnectRelay) ConnectPeer(stream tunnelv1.TunnelRelay_ConnectPeerServer) error {
	frame, err := stream.Recv()
	if err != nil {
		return err
	}
	if frame.GetPeerOpen().GetSessionID() != "session" {
		return status.Error(codes.InvalidArgument, "missing session")
	}
	if r.openLocal {
		if err := stream.Send(&tunnelv1.TunnelFrame{Payload: &tunnelv1.TunnelFrame_StreamOpen{
			StreamOpen: &tunnelv1.StreamOpen{StreamID: 1},
		}}); err != nil {
			return err
		}
		<-stream.Context().Done()
		return stream.Context().Err()
	}
	if r.calls.Add(1) == 1 {
		return r.firstError
	}
	return status.Error(codes.PermissionDenied, "terminal")
}

func TestRunConnectorReconnectsAfterDisconnect(t *testing.T) {
	for name, first := range map[string]error{"EOF": nil, "unavailable": status.Error(codes.Unavailable, "disconnected")} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			relay := &disconnectRelay{firstError: first}
			target := serveTestRelay(t, relay)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			err := RunConnector(ctx, ConnectorConfig{
				SessionID: "session", ClientEdgeTarget: target, RelayInsecure: true,
				ProxyMode: "direct", PingInterval: time.Hour,
			})
			if status.Code(err) != codes.PermissionDenied || relay.calls.Load() != 2 {
				t.Fatalf("expected a second attempt and its terminal error, got %d attempts and %v", relay.calls.Load(), err)
			}
		})
	}
}

func serveTestRelay(t *testing.T, relay *disconnectRelay) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	tunnelv1.RegisterTunnelRelayServer(server, relay)
	t.Cleanup(server.Stop)
	go server.Serve(listener)
	return listener.Addr().String()
}

func TestRunConnectorCancellationClosesLocalStream(t *testing.T) {
	target := serveTestRelay(t, &disconnectRelay{openLocal: true})
	upstream, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer upstream.Close()
	deadline := time.Now().Add(5 * time.Second)
	if err := upstream.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithDeadline(t.Context(), deadline)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- RunConnector(ctx, ConnectorConfig{
			SessionID: "session", ClientEdgeTarget: target, RelayInsecure: true, ProxyMode: "direct",
			LocalTarget: upstream.Addr().String(), PingInterval: time.Hour, MaxStreams: 1,
		})
	}()
	conn, err := upstream.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetReadDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled connector returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("connector did not exit on cancellation")
	}
	var data [1]byte
	if _, err := conn.Read(data[:]); err != io.EOF {
		t.Fatalf("local connection remained open: %v", err)
	}
}
