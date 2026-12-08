package internal

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_dispatches_fresh(t *testing.T) {
	d := dispatches{}

	// the event from a: a and b succeeded, c did not run yet
	assert.True(t, d.fresh("c", map[string]int{"a": 1, "b": 1}))
	d.record("c", map[string]int{"a": 1, "b": 1})

	// the event from b comes after c started: c must not run again
	assert.False(t, d.fresh("c", map[string]int{"a": 1, "b": 1}))

	// a runs again (a watched file changed) and succeeds: c runs again
	assert.True(t, d.fresh("c", map[string]int{"a": 2, "b": 1}))
}

func Test_taskNode_markStalled(t *testing.T) {
	t.Run("running", func(t *testing.T) {
		n := &TaskNode{Phase: "running"}
		_, ok := n.markStalled(0)
		assert.True(t, ok)
		assert.Equal(t, "stalled", n.getPhase())
		phase, ok := n.unstall()
		assert.True(t, ok)
		assert.Equal(t, "running", phase)
	})
	t.Run("starting", func(t *testing.T) {
		n := &TaskNode{Phase: "starting"}
		_, ok := n.markStalled(0)
		assert.True(t, ok)
		phase, _ := n.unstall()
		assert.Equal(t, "starting", phase)
	})
	// The stall timer fires after the job succeeded. Before the fix, the
	// timer read "running", the job set "succeeded", and then the timer set
	// "stalled": the children stayed blocked and kit did not exit.
	t.Run("succeeded", func(t *testing.T) {
		n := &TaskNode{Phase: "succeeded"}
		_, ok := n.markStalled(0)
		assert.False(t, ok)
		assert.Equal(t, "succeeded", n.getPhase())
		_, ok = n.unstall()
		assert.False(t, ok)
		assert.Equal(t, "succeeded", n.getPhase())
	})
}
