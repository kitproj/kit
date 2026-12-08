package proc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/kitproj/kit/internal/types"
)

type host struct {
	log  *log.Logger
	spec types.Spec
	types.Task
	pid int
}

func (h *host) Run(ctx context.Context, stdout, stderr io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	environ, err := types.Environ(h.spec, h.Task)
	if err != nil {
		return fmt.Errorf("error getting spec environ: %w", err)
	}

	command := h.GetCommand()
	path := command[0]
	cmd := exec.CommandContext(ctx, path, append(command[1:], h.Args...)...)
	cmd.Dir = h.WorkingDir
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
	// stdout and stderr are not files, so os/exec copies them from a pipe, and
	// Wait waits for EOF on that pipe. A child that the command leaves running
	// (a daemon that a postinstall script starts, for example) holds the pipe
	// open, and without WaitDelay, Wait does not return while the child runs
	// (issue #48, tla/KitProcess.tla). WaitDelay closes the pipe that long
	// after the command exits. Then Run returns, and its deferred cancel stops
	// the process group.
	cmd.WaitDelay = h.spec.GetTerminationGracePeriod()
	// spec env takes precedence over the inherited environment (exec is last-wins)
	cmd.Env = append(os.Environ(), environ...)
	log := h.log
	log.Println("starting process")
	err = cmd.Start()
	if err != nil {
		return fmt.Errorf("failed to start process: %w", err)
	}
	// Setpgid makes the process the leader of a new process group, so the
	// group id is the pid. Do not ask the kernel: Getpgid fails with ESRCH if
	// the process has already exited, and the process may leave children behind.
	pid := cmd.Process.Pid
	h.pid = pid
	pgid := pid
	go func() {
		<-ctx.Done()
		if err := h.stop(pgid); err != nil {
			log.Printf("failed to stop process: %v", err)
		}
	}()
	err = cmd.Wait()
	if errors.Is(err, exec.ErrWaitDelay) {
		// the command exited with code 0, but a child held its output open
		log.Printf("the process exited, but a child process kept its output open for %v; the output of the child is ignored", cmd.WaitDelay)
		return nil
	}
	return err
}

func (h *host) stop(pid int) error {
	target, err := os.FindProcess(-pid)
	if err != nil {
		return fmt.Errorf("failed to find process: %w", err)
	}
	log := h.log
	if err := target.Signal(syscall.SIGTERM); ignoreProcessFinishedErr(err) != nil {
		log.Printf("failed to terminate: %v", err)
	}
	gracePeriod := h.spec.GetTerminationGracePeriod()
	time.Sleep(gracePeriod)
	err = target.Signal(os.Kill)
	if ignoreProcessFinishedErr(err) != nil {
		return fmt.Errorf("failed to kill: %w", err)
	}
	return nil
}

func ignoreProcessFinishedErr(err error) error {
	if err != nil && !strings.Contains(err.Error(), "process already finished") {
		return err
	}
	return nil
}
