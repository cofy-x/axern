package contextcmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cofy-x/axern/apps/cli/internal/command"
	"github.com/cofy-x/axern/sdk/go/clientconfig"
)

func TestImportKubernetesCommandPassesExplicitClusterSelection(t *testing.T) {
	dir := t.TempDir()
	argsPath := filepath.Join(dir, "args")
	kubectlPath := filepath.Join(dir, "kubectl")
	script := `#!/bin/sh
printf '%s\n' "$@" > "$AXERN_TEST_KUBECTL_ARGS"
printf '%s\n' '{"data":{"ca.crt":"Y2E=","client.crt":"Y2VydA==","client.key":"a2V5"}}'
`
	if err := os.WriteFile(kubectlPath, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("AXERN_TEST_KUBECTL_ARGS", argsPath)

	configPath := filepath.Join(dir, "config.json")
	runtime := command.Runtime{Options: &command.Options{ConfigPath: configPath, Output: "table"}}
	cmd := Command(runtime)
	cmd.SetArgs([]string{
		"import-kubernetes", "kind", "--namespace", "sandbox-system",
		"--secret", "sandbox-pki", "--kubeconfig", "/tmp/kubeconfig",
		"--kube-context", "kind-axern", "--cert-dir", filepath.Join(dir, "certs"),
	})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}

	actualArgs, err := os.ReadFile(argsPath)
	if err != nil {
		t.Fatal(err)
	}
	wantArgs := "--kubeconfig\n/tmp/kubeconfig\n--context\nkind-axern\n--namespace\nsandbox-system\nget\nsecret\nsandbox-pki\n--output\njson\n"
	if string(actualArgs) != wantArgs {
		t.Fatalf("kubectl args = %q, want %q", actualArgs, wantArgs)
	}
	cfg, err := clientconfig.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CurrentContext != "kind" || !strings.HasSuffix(cfg.Contexts["kind"].TLS.Key, "client.key") {
		t.Fatalf("unexpected imported context: %+v", cfg)
	}
}

func TestContextListReadsStrictConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	var out bytes.Buffer
	list := func() error {
		cmd := Command(command.Runtime{Options: &command.Options{ConfigPath: path, Output: "json"}})
		cmd.SetArgs([]string{"list"})
		cmd.SetOut(&out)
		return cmd.Execute()
	}
	if err := list(); err != nil || strings.TrimSpace(out.String()) != "[]" {
		t.Fatalf("missing config list: output %q, error %v", out.String(), err)
	}
	if err := os.WriteFile(path, []byte(`{"unknown_product_config":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := list(); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("list error = %v, want unrecognized config field", err)
	}
}
