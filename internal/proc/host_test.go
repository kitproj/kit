package proc

import (
	"bytes"
	"context"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/kitproj/kit/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// syncBuffer is an io.Writer that is not a file, as kit gives to a process,
// so os/exec copies the output from a pipe.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// Issue #48: a child that the command leaves running holds the write end of
// the output pipe. Without cmd.WaitDelay, Run waits for EOF on the pipe for as
// long as the child runs.
func TestHost_Run_childKeepsOutputOpen(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	grace := int32(1)
	h := &host{
		log:  log.New(os.Stderr, "", 0),
		spec: types.Spec{TerminationGracePeriodSeconds: &grace},
		Task: types.Task{Sh: "sleep 60 & echo $! > " + pidFile + "; echo done"},
	}
	out := &syncBuffer{}

	start := time.Now()
	result := make(chan error, 1)
	go func() { result <- h.Run(context.Background(), out, out) }()

	select {
	case err := <-result:
		assert.NoError(t, err)
	case <-time.After(15 * time.Second):
		t.Fatal("Run did not return after the command exited")
	}
	assert.Less(t, time.Since(start), 10*time.Second)
	assert.Equal(t, "done\n", out.String())

	// NoLeakInGroup: host.stop signals the process group after Run returns
	data, err := os.ReadFile(pidFile)
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	require.NoError(t, err)
	assert.Eventually(t, func() bool {
		return syscall.Kill(pid, 0) != nil
	}, 10*time.Second, 100*time.Millisecond, "the child is still alive")
}

// NoLostOutput: WaitDelay does not cut the output of a command that ends.
func TestHost_Run_allOutput(t *testing.T) {
	h := &host{
		log:  log.New(os.Stderr, "", 0),
		Task: types.Task{Sh: "seq 1 20000"},
	}
	out := &syncBuffer{}
	require.NoError(t, h.Run(context.Background(), out, out))
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	assert.Len(t, lines, 20000)
	assert.Equal(t, "20000", lines[len(lines)-1])
}

// runAndCancel runs the script, cancels the run when the script prints "up",
// and returns the output and the time from the cancel until Run returns.
func runAndCancel(t *testing.T, graceSeconds int32, script string) (string, time.Duration) {
	t.Helper()
	h := &host{
		log:  log.New(os.Stderr, "", 0),
		spec: types.Spec{TerminationGracePeriodSeconds: &graceSeconds},
		Task: types.Task{Sh: script},
	}
	out := &syncBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- h.Run(ctx, out, out) }()
	require.Eventually(t, func() bool {
		return strings.Contains(out.String(), "up\n")
	}, 10*time.Second, 10*time.Millisecond, "the script did not start")

	start := time.Now()
	cancel()
	select {
	case <-result:
	case <-time.After(20 * time.Second):
		t.Fatal("Run did not return after the cancel")
	}
	elapsed := time.Since(start)
	assert.Error(t, syscall.Kill(h.pid, 0), "the process is still alive")
	return out.String(), elapsed
}

// A cancelled process gets one SIGTERM, and the grace period to stop.
func TestHost_Run_cancelIsGraceful(t *testing.T) {
	t.Parallel()
	out, elapsed := runAndCancel(t, 10, "trap 'echo START; sleep 1; echo END; exit 0' TERM; echo up; while true; do sleep 0.1; done")
	assert.Equal(t, 1, strings.Count(out, "START\n"), out)
	assert.Contains(t, out, "END\n")
	assert.Less(t, elapsed, 5*time.Second, "Run waited for the whole grace period")
}

// A process that ignores SIGTERM is killed after the grace period.
func TestHost_Run_cancelKillsAfterGracePeriod(t *testing.T) {
	t.Parallel()
	_, elapsed := runAndCancel(t, 1, "trap '' TERM; echo up; while true; do sleep 0.1; done")
	assert.GreaterOrEqual(t, elapsed, 900*time.Millisecond)
	assert.Less(t, elapsed, 5*time.Second)
}

// With no grace period, the process is killed at once.
func TestHost_Run_cancelWithoutGracePeriod(t *testing.T) {
	t.Parallel()
	_, elapsed := runAndCancel(t, 0, "trap '' TERM; echo up; while true; do sleep 0.1; done")
	assert.Less(t, elapsed, 2*time.Second)
}

// Run does not return before a child that outlives the command is killed, even
// if the child does not hold the output open.
func TestHost_Run_cancelWaitsForChildren(t *testing.T) {
	t.Parallel()
	pidFile := filepath.Join(t.TempDir(), "pid")
	_, elapsed := runAndCancel(t, 1, "(trap '' TERM; while true; do sleep 0.1; done) >/dev/null 2>&1 & echo $! > "+pidFile+"; sleep 0.2; echo up; wait")
	assert.GreaterOrEqual(t, elapsed, 900*time.Millisecond)
	data, err := os.ReadFile(pidFile)
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	require.NoError(t, err)
	assert.Eventually(t, func() bool {
		return syscall.Kill(pid, 0) != nil
	}, 10*time.Second, 10*time.Millisecond, "the child is still alive") // init can be slow to reap it
}

// A child that has exited, but that init has not reaped, does not delay Run.
func TestHost_Run_cancelDoesNotWaitForZombies(t *testing.T) {
	t.Parallel()
	_, elapsed := runAndCancel(t, 10, "echo up; sleep 60; true")
	assert.Less(t, elapsed, time.Second)
}
