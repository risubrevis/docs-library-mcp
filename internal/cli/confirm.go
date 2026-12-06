package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
)

// errConfirmationRequired distinguishes "refused to delete from a pipe" from
// every other failure so scripts and agents get one predictable message.
var errConfirmationRequired = errors.New("confirmation required but running non-interactively; use --force to skip")

// interactiveTerminal reports whether the command's stdin is a terminal a
// human can answer a prompt in. Anything else — pipes, scripts, CI, agents —
// cannot consent to a destructive operation.
func interactiveTerminal(in io.Reader) bool {
	file, ok := in.(*os.File)
	return ok && isatty.IsTerminal(file.Fd())
}

// confirmDeletion implements the delete-confirmation contract shared by lib
// delete and section delete: --force approves immediately, a terminal answers
// a yes/no prompt, and a non-interactive stdin fails instead of guessing.
func confirmDeletion(cmd *cobra.Command, force bool, action string) error {
	if force {
		return nil
	}
	stdin := cmd.InOrStdin()
	if !interactiveTerminal(stdin) {
		return errConfirmationRequired
	}
	return confirmOnTerminal(cmd.OutOrStdout(), stdin, action)
}

// confirmOnTerminal prompts on out and resolves the typed answer from in.
func confirmOnTerminal(out io.Writer, in io.Reader, action string) error {
	fmt.Fprintf(out, "%s [y/N] ", action)
	answer, readErr := bufio.NewReader(in).ReadString('\n')
	if readErr != nil && answer == "" {
		return fmt.Errorf("read confirmation answer: %w", readErr)
	}
	if !isAffirmative(answer) {
		return fmt.Errorf("aborted: nothing was deleted")
	}
	return nil
}

// isAffirmative accepts only explicit consent; a bare Enter answer aborts.
func isAffirmative(answer string) bool {
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}
