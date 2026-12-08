package internal

import (
	"context"
	"io"
	"log"
	"os"
	"os/exec"

	"github.com/kitproj/kit/internal/types"
)

// upToDate reports whether the task can be skipped because its up-to-date checks pass,
// and the reason. Kit checks targets first, because that check is cheaper, then runs
// the status script. A task with no checks is never up to date.
func upToDate(ctx context.Context, t types.Task, spec types.Spec, out io.Writer, logger *log.Logger) (bool, string) {
	if len(t.Targets) == 0 && t.Status == "" {
		return false, ""
	}
	if len(t.Targets) > 0 && !t.Skip() {
		return false, ""
	}
	if t.Status == "" {
		return true, "targets up to date"
	}
	if err := runStatus(ctx, t, spec, out); err != nil {
		logger.Printf("status check failed: %v", err)
		return false, ""
	}
	return true, "status check passed"
}

// runStatus runs the status script on the host with "sh -c".
func runStatus(ctx context.Context, t types.Task, spec types.Spec, out io.Writer) error {
	environ, err := types.Environ(spec, t)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "sh", "-c", t.Status)
	cmd.Dir = t.WorkingDir
	cmd.Env = append(os.Environ(), environ...)
	cmd.Stdout = out
	cmd.Stderr = out
	return cmd.Run()
}
