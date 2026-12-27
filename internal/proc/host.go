package proc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/kitproj/kit/internal/types"
)

// stopPollInterval is how often stop checks if the process group still runs.
const stopPollInterval = 50 * time.Millisecond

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
	// (issue #48). WaitDelay closes the pipe that long after the command
	// exits. Then Run returns, and its deferred cancel stops the process group.
	cmd.WaitDelay = h.spec.GetTerminationGracePeriod()
	// The default Cancel sends SIGKILL to the command as soon as ctx is done, so
	// the command gets no grace period. Do nothing here: stop (below) sends
	// SIGTERM, once, to the whole process group, and SIGKILL after the grace period.
	cmd.Cancel = func() error { return nil }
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
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		if err := h.stop(pgid); err != nil {
			log.Printf("failed to stop process: %v", err)
		}
	}()
	err = cmd.Wait()
	if ctx.Err() != nil {
		// The command can exit before its children. Wait for the whole group, so
		// that kit does not exit, or start the next run, while a child still runs.
		<-stopped
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		// the command exited with code 0, but a child held its output open
		log.Printf("the process exited, but a child process kept its output open for %v; the output of the child is ignored", cmd.WaitDelay)
		return nil
	}
	return err
}

// stop sends SIGTERM to the process group, and SIGKILL if any of its processes
// still runs after the grace period. It does not wait longer than the processes run.
func (h *host) stop(pgid int) error {
	target, err := os.FindProcess(-pgid)
	if err != nil {
		return fmt.Errorf("failed to find process: %w", err)
	}
	log := h.log
	if err := target.Signal(syscall.SIGTERM); ignoreProcessFinishedErr(err) != nil {
		log.Printf("failed to terminate: %v", err)
	}
	deadline := time.Now().Add(h.spec.GetTerminationGracePeriod())
	for time.Now().Before(deadline) {
		// signal 0 only checks that there is a process to signal
		if err := target.Signal(syscall.Signal(0)); err != nil {
			return nil
		}
		// Go on to SIGKILL and do not return: a process that forked during the
		// check can be missed, and SIGKILL does nothing to a zombie.
		if onlyZombies(pgid) {
			break
		}
		time.Sleep(min(stopPollInterval, time.Until(deadline)))
	}
	err = target.Signal(os.Kill)
	if ignoreProcessFinishedErr(err) != nil {
		return fmt.Errorf("failed to kill: %w", err)
	}
	return nil
}

// onlyZombies returns true if all processes in the group have exited, but their
// parent has not reaped them. An orphan is reaped by init, which can be slow, or
// never do it (in a container, for example), and signal 0 still finds a zombie.
// Without /proc (macOS) it returns false.
func onlyZombies(pgid int) bool {
	files, _ := filepath.Glob("/proc/[0-9]*/stat")
	found := false
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			continue // the process is gone
		}
		// "pid (comm) state ppid pgrp ...", and comm can contain spaces and ")"
		stat := string(data)
		fields := strings.Fields(stat[strings.LastIndex(stat, ")")+1:])
		if len(fields) < 3 || fields[2] != strconv.Itoa(pgid) {
			continue
		}
		if fields[0] != "Z" && fields[0] != "X" {
			return false
		}
		found = true
	}
	return found
}

func ignoreProcessFinishedErr(err error) error {
	if err != nil && !strings.Contains(err.Error(), "process already finished") {
		return err
	}
	return nil
}
