package internal

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/kitproj/kit/internal/types"
	"github.com/kitproj/kit/internal/verified/dispatch"
)

type TaskNode struct {
	Name string     `json:"name"`
	Task types.Task `json:"task"`
	// logFile is the log file path
	logFile string
	// The possible phases are:
	// - "pending": Task is registered but waiting for dependencies to complete
	// - "waiting": Task's dependencies are satisfied and is ready to execute
	// - "starting": Task is initializing but not yet fully running
	// - "running": Task is actively executing
	// - "stalled": Task is running but not making progress
	// - "succeeded": Task completed successfully
	// - "failed": Task completed with errors
	// - "cancelled": Task was manually stopped
	// - "skipped": Task was intentionally not executed
	dispatch.Status
	// cancel is guarded by Status.Mutex.
	cancel func()
	// mu serializes execution so two instances of a task don't run at once
	mu *sync.Mutex
}

// markStalled sets the phase to "stalled" if the task is starting or
// running. It reads and writes the phase in one step, so it cannot overwrite
// a phase that the task goroutine set after a separate read.
func (n *TaskNode) markStalled(timeout time.Duration) (string, bool) {
	n.Status.Mutex.Lock()
	defer n.Status.Mutex.Unlock()
	if n.Phase != "starting" && n.Phase != "running" {
		return "", false
	}
	// the message ends with the old phase, so unstall can restore it
	n.Message = fmt.Sprintf("no output for %s or more while %s", timeout, n.Phase)
	n.Phase = "stalled"
	return n.Message, true
}

// unstall restores the phase from before markStalled, in one step.
func (n *TaskNode) unstall() (string, bool) {
	n.Status.Mutex.Lock()
	defer n.Status.Mutex.Unlock()
	if n.Phase != "stalled" {
		return "", false
	}
	if strings.HasSuffix(n.Message, "starting") {
		n.Phase = "starting"
	} else {
		n.Phase = "running"
	}
	n.Message = "output received"
	return n.Phase, true
}

// asParent is what the scheduler needs to know to start the children of the task.
func (n *TaskNode) asParent() dispatch.Parent {
	phaseName, generation := n.Status.Snapshot()
	return dispatch.Parent{
		Phase:      phaseName,
		Generation: generation,
		IsJob:      n.Task.GetType() == types.TaskTypeJob,
	}
}

func (n *TaskNode) getPhase() string {
	phaseName, _ := n.Status.Snapshot()
	return phaseName
}

func (n *TaskNode) getMessage() string {
	n.Status.Mutex.RLock()
	defer n.Status.Mutex.RUnlock()
	return n.Message
}

func (n *TaskNode) setCancel(cancel func()) {
	n.Status.Mutex.Lock()
	n.cancel = cancel
	n.Status.Mutex.Unlock()
}

func (n *TaskNode) doCancel() {
	n.Status.Mutex.RLock()
	cancel := n.cancel
	n.Status.Mutex.RUnlock()
	cancel()
}

// MarshalJSON takes the status lock so the phase/message/metrics fields are
// read consistently while task goroutines may be writing them.
func (n *TaskNode) MarshalJSON() ([]byte, error) {
	type alias TaskNode
	n.Status.Mutex.RLock()
	defer n.Status.Mutex.RUnlock()
	return json.Marshal((*alias)(n))
}
