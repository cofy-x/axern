package tunnelrelay

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cofy-x/axern/sdk/go/clientconfig"
	tunnelcontrolv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/tunnel/v1"
	tunnelv1 "github.com/cofy-x/axern/sdk/go/gen/axern/tunnel/v1"
	"github.com/cofy-x/axern/sdk/go/internal/grpcclient"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

// Transport is inherited from the gateway client. Each relay connection opens
// the configured files again so reconnects observe certificate rotation.
type Transport struct {
	Insecure bool
	TLS      clientconfig.TLS
	NoProxy  bool
}

type ConnectorConfig struct {
	SessionID        string
	ClientEdgeTarget string
	ClientToken      string
	LocalTarget      string
	Transport        Transport
	PingInterval     time.Duration
	DialTimeout      time.Duration
	MaxStreams       int
}

func RunConnector(ctx context.Context, config ConnectorConfig) error {
	target := config.ClientEdgeTarget
	if target == "" {
		return fmt.Errorf("tunnel session %s has no relay target", config.SessionID)
	}
	backoff := time.Second
	for {
		err := runOnce(ctx, target, config)
		if err == nil || errors.Is(err, context.Canceled) {
			return err
		}
		if isTerminalRelayError(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		if backoff < 10*time.Second {
			backoff *= 2
			if backoff > 10*time.Second {
				backoff = 10 * time.Second
			}
		}
	}
}

func runOnce(ctx context.Context, target string, config ConnectorConfig) error {
	attempt, cancel := context.WithCancel(ctx)
	defer cancel()
	conn, err := dialRelay(attempt, target, config.Transport)
	if err != nil {
		return err
	}
	defer conn.Close()
	stream, err := tunnelv1.NewTunnelRelayClient(conn).ConnectPeer(attempt)
	if err != nil {
		return err
	}
	if err := stream.Send(&tunnelv1.TunnelFrame{Payload: &tunnelv1.TunnelFrame_PeerOpen{PeerOpen: &tunnelv1.PeerOpen{
		SessionID: config.SessionID,
		PeerKind:  tunnelcontrolv1.TunnelPeerKind_TUNNEL_PEER_KIND_CLIENT,
		Token:     config.ClientToken,
	}}}); err != nil {
		return err
	}
	session := newSession(stream, config.LocalTarget, sessionConfig{
		PingInterval: config.PingInterval,
		DialTimeout:  config.DialTimeout,
		MaxStreams:   config.MaxStreams,
	})
	defer func() {
		cancel()
		session.workers.Wait()
	}()
	return session.run(attempt)
}

func dialRelay(ctx context.Context, target string, transport Transport) (*grpc.ClientConn, error) {
	var dialOptions []grpc.DialOption
	if transport.NoProxy {
		dialOptions = append(dialOptions, grpc.WithNoProxy())
	}
	if transport.Insecure {
		dialOptions = append(dialOptions, grpc.WithTransportCredentials(insecure.NewCredentials()))
	} else {
		creds, err := grpcclient.LoadTLSCredentials(transport.TLS)
		if err != nil {
			return nil, err
		}
		dialOptions = append(dialOptions, grpc.WithTransportCredentials(creds))
	}
	return grpcclient.NewReadyClient(ctx, grpcclient.PassthroughTarget(target), dialOptions...)
}

func isTerminalRelayError(err error) bool {
	code := status.Code(err)
	return code == codes.PermissionDenied || code == codes.Unauthenticated || code == codes.NotFound
}
