package tunnel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"testing/synctest"
	"time"

	tunnelcontrolv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/tunnel/v1"
	tunnelv1 "github.com/cofy-x/axern/sdk/go/gen/axern/tunnel/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestTerminalConnectorError(t *testing.T) {
	for _, code := range []codes.Code{codes.PermissionDenied, codes.Unauthenticated, codes.NotFound} {
		if !terminalConnectorError(status.Error(code, "terminal")) {
			t.Fatalf("terminalConnectorError(%s) = false, want true", code)
		}
	}
	if terminalConnectorError(status.Error(codes.Unavailable, "transient")) {
		t.Fatal("terminalConnectorError(Unavailable) = true, want false")
	}
	if terminalConnectorError(fmt.Errorf("plain error")) {
		t.Fatal("terminalConnectorError(plain error) = true, want false")
	}
}

type connectorTestPeer struct {
	ctx      context.Context
	recvErr  error
	pingErr  error
	recvDone chan struct{}
}

func (p connectorTestPeer) Send(frame *tunnelv1.TunnelFrame) error {
	if frame.GetPing() != nil {
		return p.pingErr
	}
	return nil
}

func (p connectorTestPeer) Recv() (*tunnelv1.TunnelFrame, error) {
	if p.recvDone != nil {
		defer close(p.recvDone)
	}
	if p.recvErr != nil {
		return nil, p.recvErr
	}
	<-p.ctx.Done()
	return nil, p.ctx.Err()
}

func TestConnectorReconnectEndsAttempt(t *testing.T) {
	for _, first := range []error{io.EOF, status.Error(codes.Unavailable, "disconnected")} {
		t.Run(first.Error(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				attempts := make(chan context.Context, 2)
				dials := 0
				reported := make(chan error, 1)
				dial := func(attempt context.Context, _ string, _ RelayDialConfig) (RelayPeerStream, io.Closer, error) {
					dials++
					attempts <- attempt
					if dials == 1 {
						return connectorTestPeer{ctx: attempt, recvErr: first}, nil, nil
					}
					return connectorTestPeer{ctx: attempt}, nil, nil
				}
				done := make(chan error, 1)
				go func() {
					session := &tunnelcontrolv1.TunnelSession{ClientEdgeTarget: "relay"}
					report := func(err error, _ time.Duration) { reported <- err }
					done <- runConnector(ctx, session, "token", "local", RelayDialConfig{}, ConnectorConfig{}, dial, report)
				}()
				firstCtx := <-attempts
				secondCtx := <-attempts
				if !errors.Is(firstCtx.Err(), context.Canceled) || secondCtx.Err() != nil {
					t.Errorf("after reconnect: first=%v second=%v", firstCtx.Err(), secondCtx.Err())
				}
				if errors.Is(first, io.EOF) {
					select {
					case err := <-reported:
						t.Errorf("clean EOF reported: %v", err)
					default:
					}
				} else if err := <-reported; !errors.Is(err, first) {
					t.Errorf("reported %v, want %v", err, first)
				}
				cancel()
				if err := <-done; err != nil {
					t.Fatalf("cancelled connector: %v", err)
				}
				synctest.Wait()
			})
		})
	}
}

func TestConnectorHeartbeatFailureStopsReceive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		pingErr := errors.New("ping failed")
		recvDone := make(chan struct{})
		dial := func(attempt context.Context, _ string, _ RelayDialConfig) (RelayPeerStream, io.Closer, error) {
			return connectorTestPeer{ctx: attempt, pingErr: pingErr, recvDone: recvDone}, nil, nil
		}
		session := &tunnelcontrolv1.TunnelSession{ClientEdgeTarget: "relay"}
		err := runConnectorOnce(ctx, session, "token", "local", RelayDialConfig{}, ConnectorConfig{PingInterval: time.Second}, dial)
		if !errors.Is(err, pingErr) {
			t.Fatalf("expected heartbeat failure, got %v", err)
		}
		select {
		case <-recvDone:
		default:
			t.Error("receive worker still running after heartbeat failure")
		}
	})
}
