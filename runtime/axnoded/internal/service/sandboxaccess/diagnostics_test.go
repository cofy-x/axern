package sandboxaccess

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/cofy-x/axern/runtime/axnoded/internal/sandboxd/wire"
)

func TestCapabilityStatusProjectsOnlyPublicDiagnosticFields(t *testing.T) {
	const command = "operator-command"
	const lastError = "operator-detail"
	diagnostics, err := sandboxdDiagnosticsFromWire(wire.DiagnosticsResponse{
		Ready:        true,
		Capabilities: []string{"process"},
		Providers: []wire.CapabilityProvider{{
			Name:         "provider",
			Available:    true,
			Command:      command,
			LastError:    lastError,
			Dependencies: []wire.ProviderDependency{{Name: "dependency", Available: true}},
		}},
		ProviderSummary: wire.ProviderSummary{Total: 1, Available: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(diagnostics.Providers) != 1 || diagnostics.Providers[0].Command != command ||
		diagnostics.Providers[0].LastError != lastError || !strings.Contains(diagnostics.RawJSON, lastError) {
		t.Fatalf("operator diagnostics lost provider details: %+v", diagnostics)
	}
	public := sandboxCapabilityStatusFromDiagnostics(diagnostics)
	if !public.Ready || len(public.Providers) != 1 || public.Providers[0].Name != "provider" ||
		len(public.Providers[0].Dependencies) != 1 || public.Providers[0].Dependencies[0].Name != "dependency" ||
		public.ProviderSummary.Available != 1 {
		t.Fatalf("missing public capability status: %+v", public)
	}
	encoded, err := json.Marshal(public)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), command) || strings.Contains(string(encoded), lastError) {
		t.Fatalf("public capability status contains operator details: %s", encoded)
	}
}
