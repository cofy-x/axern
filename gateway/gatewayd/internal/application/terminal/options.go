package terminal

import (
	"path/filepath"
	"time"
)

const DefaultTerm = "xterm-256color"

type Options struct {
	IdleTimeout              time.Duration
	MaxDuration              time.Duration
	AccessGrantRetryAttempts int
	AccessGrantRetryDelay    time.Duration
}

// SupportsShell reports whether the terminal can launch the named shell directly.
func SupportsShell(shell string) bool {
	switch filepath.Base(shell) {
	case "sh", "bash", "ash", "dash", "zsh":
		return true
	default:
		return false
	}
}
