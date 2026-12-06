package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
)

// Exit codes follow the agent-facing contract (design D9): 0 completes the
// command, 1 reports an operational failure of a correctly invoked command,
// and 2 reports a mistake in how the command was invoked.
const (
	ExitSuccess = 0
	ExitFailure = 1
	ExitUsage   = 2
)

// UsageError marks a mistake in how a command was invoked — an unknown flag,
// a wrong argument count, a missing flag argument, or an invalid value — as
// distinct from an operational failure of a correctly invoked command.
type UsageError struct {
	err error
}

func (e *UsageError) Error() string { return e.err.Error() }
func (e *UsageError) Unwrap() error { return e.err }

// ExitCode maps a command-tree execution error onto the process exit code;
// main defers to it so the classification lives next to the command tree.
func ExitCode(err error) int {
	var usageErr *UsageError
	if errors.As(err, &usageErr) {
		return ExitUsage
	}
	return ExitFailure
}

// usageErrorf builds an invocation-mistake error from a message; the text
// stays the caller's job so it can point at the exact flags to fix.
func usageErrorf(format string, args ...any) error {
	return &UsageError{err: fmt.Errorf(format, args...)}
}

// asUsageError re-tags positional-argument failures as usage errors without
// altering their message.
func asUsageError(err error) error {
	if err == nil {
		return nil
	}
	return &UsageError{err: err}
}

// noArgs rejects unexpected positional arguments with the usage exit code.
func noArgs(cmd *cobra.Command, args []string) error {
	return asUsageError(cobra.NoArgs(cmd, args))
}

// exactArgs rejects an unexpected positional-argument count with the usage
// exit code.
func exactArgs(count int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		return asUsageError(cobra.ExactArgs(count)(cmd, args))
	}
}

// flagUseError adapts pflag parse failures to the UsageError contract; cobra
// calls this hook for every command via inheritance from the root.
func flagUseError(cmd *cobra.Command, err error) error {
	return &UsageError{err: err}
}
