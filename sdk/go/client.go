package axernsdk

import (
	"context"
	"fmt"
	"strings"

	"github.com/cofy-x/axern/sdk/go/clientconfig"
	environmentv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/environment/v1"
	runv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/run/v1"
	tunnelcontrolv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/tunnel/v1"
	workspacev1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/workspace/v1"
	nodesandboxv1 "github.com/cofy-x/axern/sdk/go/gen/axern/node/sandbox/v1"
	"github.com/cofy-x/axern/sdk/go/internal/grpcclient"
	"github.com/cofy-x/axern/sdk/go/internal/tunnelrelay"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Client is the root Axern Go SDK client.
type Client struct {
	conn         *grpc.ClientConn
	ownsConn     bool
	relayOptions tunnelrelay.Transport
	environments environmentv1.EnvironmentControlClient
	runs         runv1.RunControlClient
	workspaces   workspacev1.WorkspaceControlClient
	tunnels      tunnelcontrolv1.TunnelControlClient
	nodes        nodesandboxv1.NodeSandboxClient
}

// ClientOption configures a Client.
type ClientOption func(*clientConfig) error

type clientConfig struct {
	conn                 *grpc.ClientConn
	dialOptions          []grpc.DialOption
	relayOptions         tunnelrelay.Transport
	customDialOptions    bool
	transportCredentials bool
}

const (
	// ProxyModeEnv uses gRPC's environment proxy configuration.
	ProxyModeEnv = clientconfig.ProxyModeEnv
	// ProxyModeDirect bypasses environment proxies for all SDK connections.
	ProxyModeDirect = clientconfig.ProxyModeDirect
)

// WithControlConn uses an existing control-plane gRPC connection.
func WithControlConn(conn *grpc.ClientConn) ClientOption {
	return func(config *clientConfig) error {
		config.conn = conn
		return nil
	}
}

// WithDialOptions appends gRPC dial options for the control-plane connection.
func WithDialOptions(options ...grpc.DialOption) ClientOption {
	return func(config *clientConfig) error {
		config.dialOptions = append(config.dialOptions, options...)
		config.customDialOptions = true
		return nil
	}
}

// WithProxyMode configures proxy handling for both control-plane and tunnel relay connections.
func WithProxyMode(mode string) ClientOption {
	mode = strings.ToLower(strings.TrimSpace(mode))
	return func(config *clientConfig) error {
		switch mode {
		case "", ProxyModeEnv:
			config.relayOptions.NoProxy = false
		case ProxyModeDirect:
			config.relayOptions.NoProxy = true
		default:
			return fmt.Errorf("proxy mode must be %q or %q", ProxyModeEnv, ProxyModeDirect)
		}
		return nil
	}
}

// WithTLS configures mutual TLS for the control-plane connection.
func WithTLS(caCertPath, certPath, keyPath, serverName string) ClientOption {
	return func(config *clientConfig) error {
		files := clientconfig.TLS{CACert: caCertPath, Cert: certPath, Key: keyPath, ServerName: serverName}
		creds, err := grpcclient.LoadTLSCredentials(files)
		if err != nil {
			return err
		}
		config.dialOptions = append(config.dialOptions, grpc.WithTransportCredentials(creds))
		config.transportCredentials = true
		config.relayOptions.TLS = files
		return nil
	}
}

// NewClient connects to the Axern control plane at target.
func NewClient(ctx context.Context, target string, options ...ClientOption) (*Client, error) {
	config := clientConfig{}
	for _, option := range options {
		if err := option(&config); err != nil {
			return nil, err
		}
	}
	if config.relayOptions.NoProxy {
		config.dialOptions = append(config.dialOptions, grpc.WithNoProxy())
	}
	if !config.transportCredentials && !config.customDialOptions {
		config.dialOptions = append(config.dialOptions, grpc.WithTransportCredentials(insecure.NewCredentials()))
		config.relayOptions.Insecure = true
	}
	conn := config.conn
	ownsConn := false
	if conn == nil {
		var err error
		conn, err = grpcclient.NewReadyClient(ctx, grpcclient.PassthroughTarget(target), config.dialOptions...)
		if err != nil {
			return nil, err
		}
		ownsConn = true
	}
	return &Client{
		conn:         conn,
		ownsConn:     ownsConn,
		relayOptions: config.relayOptions,
		environments: environmentv1.NewEnvironmentControlClient(conn),
		runs:         runv1.NewRunControlClient(conn),
		workspaces:   workspacev1.NewWorkspaceControlClient(conn),
		tunnels:      tunnelcontrolv1.NewTunnelControlClient(conn),
		nodes:        nodesandboxv1.NewNodeSandboxClient(conn),
	}, nil
}

// Close closes the control-plane connection when the client owns it.
func (c *Client) Close() error {
	if c == nil || !c.ownsConn || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

func countNonEmpty(values ...string) int {
	count := 0
	for _, value := range values {
		if value != "" {
			count++
		}
	}
	return count
}

func defaultString(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func cloneMap(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	clone := make(map[string]string, len(values))
	for key, value := range values {
		clone[key] = value
	}
	return clone
}
