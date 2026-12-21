package internal

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/kitproj/kit/internal/types"
	"github.com/kitproj/kit/internal/verified/phase"
)

type TaskNode struct {
	Name string     `json:"name"`
	Task types.Task `json:"task"`
	// logFile is the log file path
	logFile string
	// Phase represents the current execution state of the task:
	// - "pending": Task is registered but waiting for dependencies to complete
	// - "waiting": Task's dependencies are satisfied and is ready to execute
	// - "starting": Task is initializing but not yet fully running
	// - "running": Task is actively executing
	// - "stalled": Task is running but not making progress
	// - "succeeded": Task completed successfully
	// - "failed": Task completed with errors
	// - "cancelled": Task was manually stopped
	// - "skipped": Task was intentionally not executed
	Phase string `json:"phase"`
	// the message for the task phase, e.g. "exit code 1'
	Message string `json:"message,omitempty"`
	// cancel function
	cancel func()
	// mu serializes execution so two instances of a task don't run at once
	mu *sync.Mutex
	// gen counts the times this node let its children start
	gen int
	// status guards the Phase, Message, gen and cancel fields, which are
	// written by task/timer goroutines and read by the main loop and the server
	status sync.RWMutex
}

func (n *TaskNode) setStatus(phase, message string, releasesChildren bool) {
	n.status.Lock()
	n.Phase = phase
	n.Message = message
	// Publish readiness and its generation together. Another parent's queued
	// event can use this snapshot before this parent sends its own event.
	if releasesChildren {
		n.gen++
	}
	n.status.Unlock()
}

// markStalled sets the phase to "stalled" if the task is starting or
// running. It reads and writes the phase in one step, so it cannot overwrite
// a phase that the task goroutine set after a separate read.
func (n *TaskNode) markStalled(timeout time.Duration) (string, bool) {
	n.status.Lock()
	defer n.status.Unlock()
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
	n.status.Lock()
	defer n.status.Unlock()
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

func (n *TaskNode) parentStatus() (phaseName string, generation int, blocked bool) {
	n.status.RLock()
	defer n.status.RUnlock()
	return n.Phase, n.gen, phase.Blocked(n.Phase, n.Task.GetType() == types.TaskTypeJob)
}

func (n *TaskNode) getPhase() string {
	n.status.RLock()
	defer n.status.RUnlock()
	return n.Phase
}

func (n *TaskNode) getMessage() string {
	n.status.RLock()
	defer n.status.RUnlock()
	return n.Message
}

func (n *TaskNode) setCancel(cancel func()) {
	n.status.Lock()
	n.cancel = cancel
	n.status.Unlock()
}

func (n *TaskNode) doCancel() {
	n.status.RLock()
	cancel := n.cancel
	n.status.RUnlock()
	cancel()
}

// MarshalJSON takes the status lock so the phase/message/metrics fields are
// read consistently while task goroutines may be writing them.
func (n *TaskNode) MarshalJSON() ([]byte, error) {
	type alias TaskNode
	n.status.RLock()
	defer n.status.RUnlock()
	return json.Marshal((*alias)(n))
}
