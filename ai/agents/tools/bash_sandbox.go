package tools

import (
	"context"
	"os/exec"
)

// BashSandbox is an optional extension point for sandboxed bash execution
// (e.g. Linux namespaces, bubblewrap, containers). Hosts set DefaultBashSandbox
// to a concrete implementation; there is no default implementation in this package.
//
// When non-nil and the tool input has use_sandbox=true, Bash calls NewCommand
// instead of building exec.CommandContext(..., "bash", "-c", script).
// Implementations should attach the same cancellation semantics (CommandContext)
// and set Dir to workDir when appropriate.
type BashSandbox interface {
	NewCommand(ctx context.Context, script string, workDir string) (*exec.Cmd, error)
}

// DefaultBashSandbox is the optional sandbox implementation used when use_sandbox
// is true. Nil means sandboxing is never applied (default).
var DefaultBashSandbox BashSandbox
