package httpapi

import (
	"net/http"
	"strings"

	term "github.com/cofy-x/axern/gateway/gatewayd/internal/application/terminal"
)

func terminalOpenOptionsFromRequest(r *http.Request) term.OpenOptions {
	opts := term.OpenOptions{Env: map[string]string{"TERM": term.DefaultTerm}, TTY: true}
	shell := strings.TrimSpace(r.URL.Query().Get("shell"))
	if !term.SupportsShell(shell) {
		return opts
	}
	opts.Argv = []string{shell}
	return opts
}
