//go:build axern_contract

package axernsdk

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/cofy-x/axern/sdk/go/clientconfig"
	environmentv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/environment/v1"
	runv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/run/v1"
	tunnelv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/tunnel/v1"
	workspacev1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/workspace/v1"
	"github.com/cofy-x/axern/sdk/go/runstate"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

type resourceContract struct {
	CPU           []quantityCase `json:"cpu"`
	Memory        []quantityCase `json:"memory"`
	InvalidCPU    []string       `json:"invalid_cpu"`
	InvalidMemory []string       `json:"invalid_memory"`
}

type quantityCase struct {
	Input string `json:"input"`
	Value int64  `json:"value"`
}

type errorContract struct {
	RPC []errorCase `json:"rpc"`
}

type errorCase struct {
	Code      string `json:"code"`
	Number    int    `json:"number"`
	Class     string `json:"class"`
	Retryable bool   `json:"retryable"`
}

type sourceContract struct {
	Valid   []sourceCase `json:"valid"`
	Invalid []sourceCase `json:"invalid"`
}

type sourceCase struct {
	Image       string `json:"image"`
	Environment string `json:"environment"`
}

type contextContract struct {
	Valid   []contextCase `json:"valid"`
	Invalid []contextCase `json:"invalid"`
}

type contextCase struct {
	Name    string               `json:"name"`
	Context clientconfig.Context `json:"context"`
}

type commonCoreContract struct {
	Client       []string `json:"client"`
	Sandbox      []string `json:"sandbox"`
	AgentSandbox []string `json:"agent_sandbox"`
}

type networkPolicyContract struct {
	Domains struct {
		Input      []string `json:"input"`
		Normalized []string `json:"normalized"`
	} `json:"domains"`
	CIDR struct {
		CIDR     string      `json:"cidr"`
		Protocol string      `json:"protocol"`
		Ports    []PortRange `json:"ports"`
	} `json:"cidr"`
	InvalidDomains []string `json:"invalid_domains"`
	InvalidCIDRs   []string `json:"invalid_cidrs"`
}

func TestSharedResourceContract(t *testing.T) {
	var contract resourceContract
	loadContract(t, "resources.json", &contract)
	for _, item := range contract.CPU {
		got, err := parseCPUQuantity("cpu", ResourceQuantity(item.Input))
		if err != nil || got != item.Value {
			t.Fatalf("parse CPU %q = %d, %v; want %d", item.Input, got, err, item.Value)
		}
	}
	for _, item := range contract.Memory {
		got, err := parseMemoryQuantity("memory", ResourceQuantity(item.Input))
		if err != nil || got != item.Value {
			t.Fatalf("parse memory %q = %d, %v; want %d", item.Input, got, err, item.Value)
		}
	}
	for _, input := range contract.InvalidCPU {
		if _, err := parseCPUQuantity("cpu", ResourceQuantity(input)); !IsValidation(err) {
			t.Fatalf("parse CPU %q error = %v, want validation error", input, err)
		}
	}
	for _, input := range contract.InvalidMemory {
		if _, err := parseMemoryQuantity("memory", ResourceQuantity(input)); !IsValidation(err) {
			t.Fatalf("parse memory %q error = %v, want validation error", input, err)
		}
	}
}

func TestSharedErrorContract(t *testing.T) {
	var contract errorContract
	loadContract(t, "errors.json", &contract)
	for _, item := range contract.RPC {
		code := codes.Code(item.Number)
		err := mapRPCError(status.Error(code, item.Code), "contract operation", "alloc-contract")
		if got := ErrorRetryable(err); got != item.Retryable {
			t.Fatalf("ErrorRetryable(%s) = %v, want %v", item.Code, got, item.Retryable)
		}
		matched := map[string]bool{
			"not_found":         IsNotFound(err),
			"permission_denied": IsPermissionDenied(err),
			"timeout":           IsTimeout(err),
			"cancelled":         IsCancelled(err),
			"unavailable":       IsUnavailable(err),
		}
		if !matched[item.Class] {
			t.Fatalf("error %s did not match class %q: %#v", item.Code, item.Class, matched)
		}
	}
}

func TestSharedSandboxSourceContract(t *testing.T) {
	var contract sourceContract
	loadContract(t, "sandbox_sources.json", &contract)
	client := &Client{}
	check := func(item sourceCase) error {
		_, err := NewSandbox(SandboxOptions{
			Client:        client,
			Image:         item.Image,
			EnvironmentID: item.Environment,
		})
		return err
	}
	for _, item := range contract.Valid {
		if err := check(item); err != nil {
			t.Fatalf("valid source %#v: %v", item, err)
		}
	}
	for _, item := range contract.Invalid {
		if err := check(item); !IsValidation(err) {
			t.Fatalf("invalid source %#v error = %v, want validation error", item, err)
		}
	}
}

func TestSharedContextContract(t *testing.T) {
	var contract contextContract
	loadContract(t, "contexts.json", &contract)
	for _, item := range contract.Valid {
		if err := clientconfig.Validate(&item.Context); err != nil {
			t.Fatalf("valid context %q: %v", item.Name, err)
		}
	}
	for _, item := range contract.Invalid {
		if err := clientconfig.Validate(&item.Context); err == nil {
			t.Fatalf("invalid context %q was accepted", item.Name)
		}
	}
}

func TestSharedCommonCoreContract(t *testing.T) {
	var contract commonCoreContract
	loadContract(t, "common_core.json", &contract)
	clientMethods := publicMethods(reflect.TypeFor[*Client]())
	sandboxMethods := publicMethods(reflect.TypeFor[*Sandbox]())
	assertContractMethods(t, contract.Client, clientMethods, map[string]string{
		"environment_create": "CreateEnvironment",
		"environment_delete": "DeleteEnvironment",
		"run_create":         "CreateRun",
		"run_cancel":         "CancelRun",
		"workspace_create":   "CreateWorkspace",
		"workspace_get":      "GetWorkspace",
		"workspace_list":     "ListWorkspaces",
		"workspace_delete":   "DeleteWorkspace",
	})
	assertContractMethods(t, contract.Sandbox, sandboxMethods, map[string]string{
		"lifecycle_start":  "Start",
		"lifecycle_close":  "Close",
		"exec":             "Exec",
		"process":          "Process",
		"file_stat":        "Stat",
		"file_read":        "ReadFile",
		"file_write":       "WriteFile",
		"archive_upload":   "UploadDir",
		"archive_download": "DownloadDir",
		"tunnel":           "OpenTunnel",
	})
	assertContractMethods(t, contract.AgentSandbox, sandboxMethods, map[string]string{
		"capability_status":       "CapabilityStatus",
		"computer_use_status":     "ComputerUseStatus",
		"computer_use_screenshot": "ComputerUseScreenshot",
		"computer_use_display":    "ComputerUseDisplay",
		"computer_use_mouse":      "ComputerUseMouse",
		"computer_use_keyboard":   "ComputerUseKeyboard",
	})
}

func TestSharedNetworkPolicyContract(t *testing.T) {
	var contract networkPolicyContract
	loadContract(t, "network_policies.json", &contract)
	policy, err := DenyDNSNetworkPolicy(contract.Domains.Input...)
	if err != nil {
		t.Fatal(err)
	}
	if got := policy.proto().GetDnsDeny().GetDeniedDomains(); !reflect.DeepEqual(got, contract.Domains.Normalized) {
		t.Fatalf("normalized domains = %v, want %v", got, contract.Domains.Normalized)
	}
	cidrPolicy, err := NewStrictNetworkPolicy(nil, []CIDRRule{{CIDR: contract.CIDR.CIDR, Protocol: EgressProtocol(contract.CIDR.Protocol), Ports: contract.CIDR.Ports}})
	if err != nil || cidrPolicy.proto().GetStrict().GetAllowedCidrs()[0].GetCidr() != contract.CIDR.CIDR {
		t.Fatalf("CIDR policy = %v, %v", cidrPolicy, err)
	}
	for _, value := range contract.InvalidDomains {
		if _, err := AllowDomainNetworkPolicy(value); err == nil {
			t.Fatalf("invalid domain %q succeeded", value)
		}
	}
	for _, value := range contract.InvalidCIDRs {
		if _, err := NewStrictNetworkPolicy(nil, []CIDRRule{{CIDR: value, Protocol: EgressProtocolTCP, Ports: []PortRange{{Start: 443}}}}); err == nil {
			t.Fatalf("invalid CIDR %q succeeded", value)
		}
	}
}

func publicMethods(target reflect.Type) map[string]bool {
	methods := make(map[string]bool, target.NumMethod())
	for index := range target.NumMethod() {
		methods[target.Method(index).Name] = true
	}
	return methods
}

func assertContractMethods(t *testing.T, operations []string, methods map[string]bool, mapping map[string]string) {
	t.Helper()
	for _, operation := range operations {
		method, ok := mapping[operation]
		if !ok {
			t.Fatalf("shared operation %q has no Go SDK mapping", operation)
		}
		if !methods[method] {
			t.Fatalf("Go SDK method %s for shared operation %q is missing", method, operation)
		}
	}
}

func TestSharedSandboxCleanupContract(t *testing.T) {
	var scenarios []struct {
		Name               string
		Image              string
		EnvironmentID      string `json:"environment_id"`
		WorkspaceID        string `json:"workspace_id"`
		InterruptReadiness bool   `json:"interrupt_readiness"`
		FailFirstCancel    bool   `json:"fail_first_cancel"`
		Steps              []struct {
			Operation string
			Fails     bool
			Cleanup   []string
		}
	}
	loadContract(t, "sandbox_cleanup.json", &scenarios)
	for _, scenario := range scenarios {
		t.Run(scenario.Name, func(t *testing.T) {
			fake := &fakeAxernServer{}
			if scenario.InterruptReadiness {
				fake.watchErr = status.Error(codes.Canceled, "readiness interrupted")
			}
			server, dialer := newBufconnServer(t, fake)
			defer server.Stop()
			var calls []string
			var submitted []*runv1.CreateRunRequest
			failCancel := scenario.FailFirstCancel
			observeCleanup := func(ctx context.Context, method string, req, reply any, conn *grpc.ClientConn, invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
				switch request := req.(type) {
				case *runv1.CreateRunRequest:
					submitted = append(submitted, request)
				case *runv1.CancelRunRequest:
					calls = append(calls, "cancel "+request.GetRunID())
					if failCancel {
						failCancel = false
						return status.Error(codes.Unavailable, "cancel not confirmed")
					}
				case *environmentv1.DeleteEnvironmentRequest:
					calls = append(calls, "delete "+request.GetEnvironmentID())
				case *workspacev1.DeleteWorkspaceRequest:
					calls = append(calls, "delete workspace "+request.GetWorkspaceID())
				}
				return invoke(ctx, method, req, reply, conn, opts...)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			client, err := NewClient(ctx, "bufnet", WithDialOptions(grpc.WithContextDialer(dialer), grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithChainUnaryInterceptor(observeCleanup)))
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			sandbox, err := NewSandbox(SandboxOptions{Client: client, Image: scenario.Image, EnvironmentID: scenario.EnvironmentID, WorkspaceID: scenario.WorkspaceID})
			if err != nil {
				t.Fatal(err)
			}
			for _, step := range scenario.Steps {
				calls = nil
				switch step.Operation {
				case "start":
					err = sandbox.Start(ctx)
				case "close":
					err = sandbox.Close(ctx)
				default:
					t.Fatalf("unknown operation %q", step.Operation)
				}
				if (err != nil) != step.Fails || !slices.Equal(calls, step.Cleanup) {
					t.Fatalf("%s: error=%v, cleanup=%v; want fails=%v, cleanup=%v", step.Operation, err, calls, step.Fails, step.Cleanup)
				}
			}
			environmentID := scenario.EnvironmentID
			if environmentID == "" {
				environmentID = "env-1"
			}
			if len(submitted) != 1 || submitted[0].GetEnvironmentID() != environmentID || submitted[0].GetWorkspaceID() != scenario.WorkspaceID {
				t.Fatalf("unexpected Run submissions: %v", submitted)
			}
		})
	}
}

func TestOpenTunnelUsesLatestClientPeerEvent(t *testing.T) {
	var histories struct {
		Disconnected []string
		Reconnected  []string
	}
	loadContract(t, "tunnel_peer_events.json", &histories)
	for _, tc := range []struct {
		name   string
		events []string
		ready  bool
	}{
		{"disconnected", histories.Disconnected, false},
		{"reconnected", histories.Reconnected, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if len(tc.events) == 0 {
				t.Fatal("missing event history")
			}
			fake := &fakeAxernServer{}
			for _, name := range tc.events {
				value, ok := tunnelv1.TunnelSessionEventType_value[name]
				if !ok {
					t.Fatalf("unknown event type %q", name)
				}
				fake.tunnelEvents = append(fake.tunnelEvents, &tunnelv1.TunnelSessionEvent{EventType: tunnelv1.TunnelSessionEventType(value)})
			}
			ctx, sandbox := startTunnelTest(t, fake)
			defer sandbox.Close(ctx)
			tunnel, err := sandbox.OpenTunnel(ctx, TunnelOptions{Upstream: "127.0.0.1:8080", ReadyTimeout: 50 * time.Millisecond})
			if tc.ready {
				if err != nil || tunnel == nil || tunnel.SessionID() != "tun-1" {
					t.Fatalf("open reconnected tunnel = %v, error = %v", tunnel, err)
				}
			} else if err == nil || tunnel != nil || fake.revokedTunnelSessionID != "tun-1" {
				t.Fatalf("open disconnected tunnel = %v, error = %v, revoked = %q", tunnel, err, fake.revokedTunnelSessionID)
			}
		})
	}
}

func loadContract(t *testing.T, name string, target any) {
	t.Helper()
	path := filepath.Join("..", "contracts", "v1", name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatal(err)
	}
}

func TestRunStateContract(t *testing.T) {
	var states []struct {
		Name     string
		Value    runv1.RunStatus
		Terminal bool
	}
	loadContract(t, "run_states.json", &states)
	var terminalNames []string
	names := make(map[int32]string)
	for _, state := range states {
		names[int32(state.Value)] = state.Name
		if runstate.IsTerminal(state.Value) != state.Terminal {
			t.Fatalf("%s: terminal = %t, want %t", state.Name, !state.Terminal, state.Terminal)
		}
		if state.Terminal {
			terminalNames = append(terminalNames, state.Name)
		}
	}
	if !reflect.DeepEqual(names, runv1.RunStatus_name) {
		t.Fatalf("fixture states %v differ from the protobuf enum %v", names, runv1.RunStatus_name)
	}
	if !slices.Equal(runstate.TerminalNames(), terminalNames) || runstate.IsTerminal(runv1.RunStatus(99)) {
		t.Fatal("unexpected terminal Run statuses")
	}
}
