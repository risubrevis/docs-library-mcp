package cli

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
)

// serviceManager restarts the docs-library-mcp systemd unit at whichever
// level (user or system) currently runs it; an empty level means no unit is
// active.
type serviceManager interface {
	restartIfActive(ctx context.Context) (level string, err error)
}

type systemdManager struct {
	unit   string
	runner commandRunner
}

func newSystemdManager() systemdManager {
	return systemdManager{unit: "docs-library-mcp", runner: osCommandRunner{}}
}

func (m systemdManager) restartIfActive(ctx context.Context) (string, error) {
	if m.isActive(ctx, true) {
		return "user", m.restart(ctx, true)
	}
	if m.isActive(ctx, false) {
		return "system", m.restart(ctx, false)
	}
	return "", nil
}

// isActive treats every probe failure — missing systemctl, no user bus,
// inactive unit — as "not active"; probing systemd is best-effort by design.
func (m systemdManager) isActive(ctx context.Context, userLevel bool) bool {
	code, err := m.runner.run(ctx, "systemctl", systemctlArgs(userLevel, "is-active", m.unit)...)
	return err == nil && code == 0
}

func (m systemdManager) restart(ctx context.Context, userLevel bool) error {
	code, err := m.runner.run(ctx, "systemctl", systemctlArgs(userLevel, "restart", m.unit)...)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("systemctl exited with status %d", code)
	}
	return nil
}

func systemctlArgs(userLevel bool, action, unit string) []string {
	if userLevel {
		return []string{"--user", action, unit}
	}
	return []string{action, unit}
}

// commandRunner runs a process and reports its exit status; a non-nil error
// means the process could not be started at all.
type commandRunner interface {
	run(ctx context.Context, name string, args ...string) (exitCode int, err error)
}

type osCommandRunner struct{}

func (osCommandRunner) run(ctx context.Context, name string, args ...string) (int, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), nil
		}
		return 0, err
	}
	return 0, nil
}
