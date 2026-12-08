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

// Issue #48 and tla/KitProcess.tla (PipeHang): a child that the command
// leaves running holds the write end of the output pipe. Without
// cmd.WaitDelay, Run waits for EOF on the pipe for as long as the child runs.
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
