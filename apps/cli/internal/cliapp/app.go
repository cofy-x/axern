package cliapp

import (
	"fmt"
	"os"

	"github.com/cofy-x/axern/apps/cli/internal/command"
	admincmd "github.com/cofy-x/axern/apps/cli/internal/commands/admin"
	contextcmd "github.com/cofy-x/axern/apps/cli/internal/commands/context"
	devcmd "github.com/cofy-x/axern/apps/cli/internal/commands/dev"
	doctorcmd "github.com/cofy-x/axern/apps/cli/internal/commands/doctor"
	"github.com/cofy-x/axern/apps/cli/internal/commands/environment"
	identitycmd "github.com/cofy-x/axern/apps/cli/internal/commands/identity"
	namespacecmd "github.com/cofy-x/axern/apps/cli/internal/commands/namespace"
	previewcmd "github.com/cofy-x/axern/apps/cli/internal/commands/preview"
	"github.com/cofy-x/axern/apps/cli/internal/commands/quota"
	"github.com/cofy-x/axern/apps/cli/internal/commands/run"
	"github.com/cofy-x/axern/apps/cli/internal/commands/secret"
	servercmd "github.com/cofy-x/axern/apps/cli/internal/commands/server"
	sshcmd "github.com/cofy-x/axern/apps/cli/internal/commands/ssh"
	tunnelcmd "github.com/cofy-x/axern/apps/cli/internal/commands/tunnel"
	workspacecmd "github.com/cofy-x/axern/apps/cli/internal/commands/workspace"
	"github.com/cofy-x/axern/sdk/go/clientconfig"
	"github.com/spf13/cobra"
)

func New(version string) *cobra.Command {
	configPath := os.Getenv("AXERN_CONFIG")
	if configPath == "" {
		configPath = clientconfig.DefaultPath()
	}
	options := &command.Options{ConfigPath: configPath, Output: "table"}
	root := &cobra.Command{
		Use:           "axern",
		Short:         "Manage Axern execution, workspaces, and host services",
		Version:       version,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.SetOut(os.Stdout)
	root.SetErr(os.Stderr)
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return command.Usage(err) })
	flags := root.PersistentFlags()
	flags.StringVar(&options.ConfigPath, "config", configPath, "path to the Axern context file")
	flags.StringVar(&options.ContextName, "context", os.Getenv("AXERN_CONTEXT"), "Axern context name")
	flags.StringVar(&options.Endpoint, "endpoint", "", "gateway gRPC endpoint")
	flags.StringVar(&options.TLSCACert, "tls-ca-cert", "", "gateway CA certificate")
	flags.StringVar(&options.TLSCert, "tls-cert", "", "client certificate")
	flags.StringVar(&options.TLSKey, "tls-key", "", "client private key")
	flags.StringVar(&options.TLSServerName, "tls-server-name", "", "TLS server name")
	flags.StringVar(&options.ProxyMode, "proxy-mode", "", "proxy mode: env or direct")
	flags.DurationVar(&options.Timeout, "timeout", 0, "overall command timeout; 0 disables it")
	flags.StringVarP(&options.Output, "output", "o", "table", "output format: table or json")
	runtime := command.Runtime{Options: options, Root: root}
	versionCommand := &cobra.Command{
		Use:   "version",
		Short: "Print the Axern CLI version",
		Args:  command.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), version)
			return err
		},
	}
	root.PersistentPreRunE = func(_ *cobra.Command, _ []string) error {
		return runtime.ValidateOutput()
	}
	root.AddCommand(
		versionCommand,
		doctorcmd.Command(runtime),
		contextcmd.Command(runtime),
		admincmd.Command(runtime),
		identitycmd.Command(runtime),
		devcmd.Command(runtime, version),
		servercmd.Command(runtime),
		workspacecmd.Command(runtime),
		environment.Command(runtime),
		namespacecmd.Command(runtime),
		secret.Command(runtime),
		run.Command(runtime),
		previewcmd.Command(runtime),
		quota.Command(runtime),
		tunnelcmd.Command(runtime),
		sshcmd.Command(runtime),
	)
	root.InitDefaultCompletionCmd()
	return root
}

func Execute(root *cobra.Command, args []string) error {
	root.SetArgs(args)
	cmd, remaining, lookupErr := root.Find(args)
	if lookupErr == nil && cmd.HasParent() && cmd.HasSubCommands() && !cmd.Runnable() {
		return executeGroup(cmd, remaining)
	}
	// ExecuteC installs Cobra's help and completion commands before resolving them.
	resolved, err := root.ExecuteC()
	if resolved == root && lookupErr != nil {
		return command.Usage(err)
	}
	return err
}

// Cobra shows help for a non-runnable group before validating its arguments.
func executeGroup(cmd *cobra.Command, args []string) error {
	cmd.InitDefaultHelpFlag()
	if err := cmd.ParseFlags(args); err != nil {
		return cmd.FlagErrorFunc()(cmd, err)
	}
	help, err := cmd.Flags().GetBool("help")
	if err != nil {
		return err
	}
	if !help {
		if err := command.NoArgs(cmd, cmd.Flags().Args()); err != nil {
			return err
		}
	}
	return cmd.Help()
}
