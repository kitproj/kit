package internal

import (
	"testing"

	"github.com/kitproj/kit/internal/verified/dispatch"
	"github.com/stretchr/testify/assert"
)

func TestDispatchFresh(t *testing.T) {
	// the event from a: a and b succeeded, c did not run yet
	first := []int{1, 1}
	assert.True(t, dispatch.Fresh(nil, first, false))

	// the event from b comes after c started: c must not run again
	assert.False(t, dispatch.Fresh(first, []int{1, 1}, true))

	// a runs again (a watched file changed) and succeeds: c runs again
	assert.True(t, dispatch.Fresh(first, []int{2, 1}, true))
}

func TestTaskNodePublishesCompletionGeneration(t *testing.T) {
	node := TaskNode{Status: dispatch.Status{Phase: "running"}}
	before, generation, blocked := node.parentStatus()
	assert.Equal(t, "running", before)
	assert.Zero(t, generation)
	assert.True(t, blocked)

	node.Status.Update("succeeded", "", true)
	completed, generation, blocked := node.parentStatus()
	assert.Equal(t, "succeeded", completed)
	assert.Equal(t, 1, generation)
	assert.False(t, blocked)

	node.Status.Update("waiting", "", false)
	_, generation, blocked = node.parentStatus()
	assert.Equal(t, 1, generation)
	assert.True(t, blocked)
}

func Test_taskNode_markStalled(t *testing.T) {
	t.Run("running", func(t *testing.T) {
		n := &TaskNode{Status: dispatch.Status{Phase: "running"}}
		_, ok := n.markStalled(0)
		assert.True(t, ok)
		assert.Equal(t, "stalled", n.getPhase())
		phase, ok := n.unstall()
		assert.True(t, ok)
		assert.Equal(t, "running", phase)
	})
	t.Run("starting", func(t *testing.T) {
		n := &TaskNode{Status: dispatch.Status{Phase: "starting"}}
		_, ok := n.markStalled(0)
		assert.True(t, ok)
		phase, _ := n.unstall()
		assert.Equal(t, "starting", phase)
	})
	// The stall timer fires after the job succeeded. Before the fix, the
	// timer read "running", the job set "succeeded", and then the timer set
	// "stalled": the children stayed blocked and kit did not exit.
	t.Run("succeeded", func(t *testing.T) {
		n := &TaskNode{Status: dispatch.Status{Phase: "succeeded"}}
		_, ok := n.markStalled(0)
		assert.False(t, ok)
		assert.Equal(t, "succeeded", n.getPhase())
		_, ok = n.unstall()
		assert.False(t, ok)
		assert.Equal(t, "succeeded", n.getPhase())
	})
}
