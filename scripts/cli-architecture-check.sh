#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

source "$repo_root/scripts/verification/architecture.sh"

expected_internal_packages='apps/cli/internal/application
apps/cli/internal/cliapp
apps/cli/internal/command
apps/cli/internal/commands
apps/cli/internal/config
apps/cli/internal/controlv1
apps/cli/internal/localbundle
apps/cli/internal/localruntime
apps/cli/internal/output
apps/cli/internal/parse
apps/cli/internal/resourcespec
apps/cli/internal/serverruntime
apps/cli/internal/tunnelrelay'

check_output \
	"apps/cli/internal top-level packages must stay intentional" \
	"$expected_internal_packages" \
	directories apps/cli/internal

expected_application_packages='apps/cli/internal/application/admin
apps/cli/internal/application/doctor
apps/cli/internal/application/environment
apps/cli/internal/application/namespace
apps/cli/internal/application/preview
apps/cli/internal/application/quota
apps/cli/internal/application/run
apps/cli/internal/application/secret
apps/cli/internal/application/tunnel
apps/cli/internal/application/workspace'

check_output \
	"application packages must be explicit product use-case domains" \
	"$expected_application_packages" \
	directories apps/cli/internal/application

expected_command_packages='apps/cli/internal/commands/admin
apps/cli/internal/commands/context
apps/cli/internal/commands/dev
apps/cli/internal/commands/doctor
apps/cli/internal/commands/environment
apps/cli/internal/commands/identity
apps/cli/internal/commands/namespace
apps/cli/internal/commands/preview
apps/cli/internal/commands/quota
apps/cli/internal/commands/run
apps/cli/internal/commands/secret
apps/cli/internal/commands/server
apps/cli/internal/commands/ssh
apps/cli/internal/commands/tunnel
apps/cli/internal/commands/workspace'

check_output \
	"command packages must mirror the public CLI command surface" \
	"$expected_command_packages" \
	directories apps/cli/internal/commands

check_empty \
	"CLI must use public product APIs only, never private control/runtime/network internals" \
	matches -n '"github\.com/cofy-x/axern/(control|runtime|network)/.*/internal|"github\.com/cofy-x/axern/control/controld/internal' apps/cli -g '*.go'

check_empty \
	"CLI must not depend on implementation-only local operator packages" \
	matches -n '"github\.com/cofy-x/axern/runtime/axnoded/axctl|"github\.com/cofy-x/axern/runtime/.*/internal|"github\.com/cofy-x/axern/network/.*/internal' apps/cli -g '*.go'

check_empty \
	"application packages must not depend on command, output, cliapp, config files, or urfave/cli" \
	matches -n '"github\.com/cofy-x/axern/apps/cli/internal/(commands|output|cliapp|config)(/|")|"github\.com/urfave/cli' apps/cli/internal/application -g '*.go'

check_empty \
	"application packages must not open control-plane sessions or construct concrete CLI clients" \
	matches -n '"github\.com/cofy-x/axern/apps/cli/internal/controlv1|controlv1\.Open|grpc\.DialContext|New[A-Za-z]+Client' apps/cli/internal/application -g '*.go'

check_empty \
	"application packages must not render directly to terminal or JSON" \
	matches -n '"encoding/json"|"text/tabwriter"|os\.Stdout|os\.Stderr|fmt\.Print|protojson' apps/cli/internal/application -g '*.go'

check_empty \
	"command packages must not import sibling command packages" \
	matches -n '"github\.com/cofy-x/axern/apps/cli/internal/commands/(context|environment|run|secret|ssh)(/|")|"github\.com/cofy-x/axern/apps/cli/internal/commands/tunnel"' apps/cli/internal/commands -g '*.go'

check_empty \
	"command adapters must not own shared product renderers or proto JSON rendering" \
	matches -n 'func Render|func printJSON|protojson|protoreflect' apps/cli/internal/commands -g '*.go'

check_empty \
	"command adapters must use application services instead of raw controlv1 Dial/CommandContext helpers" \
	matches -n 'controlv1\.(Dial|CommandContext)' apps/cli/internal/commands -g '*.go'

check_empty \
	"run command adapters must not orchestrate environment resolution directly" \
	matches -n 'application/environment|ResolveID' apps/cli/internal/commands/run -g '*.go'

check_empty \
	"output package must not depend on commands, application, config, controlv1, parse, or urfave/cli" \
	matches -n '"github\.com/cofy-x/axern/apps/cli/internal/(commands|application|config|controlv1|parse)(/|")|"github\.com/urfave/cli' apps/cli/internal/output -g '*.go'

check_empty \
	"parse package must stay pure and must not depend on CLI framework, IO, networking, or local app layers" \
	matches -n '"github\.com/cofy-x/axern/apps/cli/internal/|"github\.com/urfave/cli|"os"|"io"|"net"|"context"|grpc|protojson' apps/cli/internal/parse -g '*.go'

check_empty \
	"controlv1 must own session/client construction but not command behavior or rendering" \
	matches -n '"github\.com/cofy-x/axern/apps/cli/internal/(commands|application|output|parse)(/|")|fmt\.Print|os\.Stdout|os\.Stderr|text/tabwriter' apps/cli/internal/controlv1 -g '*.go'

check_empty \
	"cliapp must remain the composition root and must not import application, output, or parse packages directly" \
	matches -n '"github\.com/cofy-x/axern/apps/cli/internal/(application|output|parse)(/|")' apps/cli/internal/cliapp -g '*.go'

check_empty \
	"command domain command.go files should aggregate subcommands, not hold command actions" \
	matches -n 'Action:[[:space:]]*func|func .*\(ctx \*cli\.Context\) error' apps/cli/internal/commands/{admin,context,environment,namespace,quota,run,secret,tunnel}/command.go -g '*.go'

check_empty \
	"do not reintroduce transitional type aliases" \
	matches -n '^type[[:space:]]+[A-Za-z_][A-Za-z0-9_]*[[:space:]]*=' apps/cli/internal -g '*.go'

check_empty \
	"do not re-export functions as alias bridges" \
	matches -n '^var[[:space:]]+[A-Z][A-Za-z0-9_]*[[:space:]]*=[[:space:]]*[A-Za-z_][A-Za-z0-9_]*\.' apps/cli/internal -g '*.go'

check_empty \
	"avoid catch-all helper files in command, application, parse, and output layers" \
	find apps/cli/internal/commands apps/cli/internal/application apps/cli/internal/parse apps/cli/internal/output -name helpers.go -o -name helper.go

finish_checks
