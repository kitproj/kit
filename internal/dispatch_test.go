package internal

import (
	"testing"

	"github.com/kitproj/kit/internal/types"
	"github.com/kitproj/kit/internal/verified/dispatch"
	"github.com/stretchr/testify/assert"
)

func TestDispatchStart(t *testing.T) {
	// c depends on the jobs a and b
	parents := func(phaseA string, genA int, phaseB string, genB int) []dispatch.Parent {
		return []dispatch.Parent{
			{Phase: phaseA, Generation: genA, IsJob: true},
			{Phase: phaseB, Generation: genB, IsJob: true},
		}
	}
	both := parents("succeeded", 1, "succeeded", 1)
	last := []int{1, 1}

	// b still runs
	assert.False(t, dispatch.Start(parents("succeeded", 1, "running", 0), nil, false, true))

	// the event from a: a and b succeeded, c did not run yet
	assert.True(t, dispatch.Start(both, nil, false, true))

	// the event from b comes after c started: c must not run again
	assert.False(t, dispatch.Start(both, last, true, true))

	// a watched file of c changed: c runs again
	assert.True(t, dispatch.Start(both, last, true, false))

	// a runs again (a watched file changed): c waits for it, also if a watched file of c changed
	assert.False(t, dispatch.Start(parents("running", 1, "succeeded", 1), last, true, true))
	assert.False(t, dispatch.Start(parents("running", 1, "succeeded", 1), last, true, false))

	// a succeeds: c runs again
	assert.True(t, dispatch.Start(parents("succeeded", 2, "succeeded", 1), last, true, true))
}

// The rule was in RunSubgraph and in Fresh, which had no contract. Start must
// give the same result for each pair of parents.
func TestDispatchStartIsTheOldRule(t *testing.T) {
	blocked := func(phase string, isJob bool) bool {
		switch phase {
		case "running", "stalled":
			return isJob
		case "succeeded", "skipped":
			return false
		default:
			return true
		}
	}
	old := func(parents []dispatch.Parent, last []int, dispatched, fromParent bool) bool {
		for _, p := range parents {
			if blocked(p.Phase, p.IsJob) {
				return false
			}
		}
		if !fromParent || !dispatched {
			return true
		}
		for i, p := range parents {
			if p.Generation > last[i] {
				return true
			}
		}
		return false
	}

	var all []dispatch.Parent
	for _, phase := range []string{"", "pending", "waiting", "starting", "running", "stalled", "succeeded", "failed", "cancelled", "skipped"} {
		for gen := range 3 {
			all = append(all, dispatch.Parent{Phase: phase, Generation: gen, IsJob: true}, dispatch.Parent{Phase: phase, Generation: gen})
		}
	}
	check := func(parents []dispatch.Parent, last []int) {
		for _, fromParent := range []bool{true, false} {
			for _, dispatched := range []bool{true, false} {
				want := old(parents, last, dispatched, fromParent)
				if got := dispatch.Start(parents, last, dispatched, fromParent); got != want {
					t.Fatalf("Start(%v, %v, %v, %v) = %v, want %v", parents, last, dispatched, fromParent, got, want)
				}
			}
		}
	}
	check(nil, nil)
	for _, a := range all {
		check([]dispatch.Parent{a}, []int{1})
		for _, b := range all {
			check([]dispatch.Parent{a, b}, []int{1, 1})
			check([]dispatch.Parent{a, b}, []int{0, 2})
		}
	}
}

func TestTaskNodePublishesCompletionGeneration(t *testing.T) {
	node := TaskNode{Task: types.Task{Type: types.TaskTypeJob}, Status: dispatch.Status{Phase: "running"}}
	assert.Equal(t, dispatch.Parent{Phase: "running", IsJob: true}, node.asParent())

	run := node.Status.Begin()
	assert.Equal(t, "waiting", node.Status.Result())
	assert.True(t, node.Status.Update(run, "succeeded", "", true))
	assert.Equal(t, dispatch.Parent{Phase: "succeeded", Generation: 1, IsJob: true}, node.asParent())
	assert.Equal(t, "succeeded", node.Status.Result())

	// a new run does not change the phase before it starts, but kit must not exit
	newer := node.Status.Begin()
	assert.Equal(t, dispatch.Parent{Phase: "succeeded", Generation: 1, IsJob: true}, node.asParent())
	assert.Equal(t, "waiting", node.Status.Result())
	assert.True(t, node.Status.Update(run, "cancelled", "", false))
	assert.Equal(t, "cancelled", node.getPhase())
	assert.Equal(t, "waiting", node.Status.Result())

	// after that, the old run says nothing
	assert.True(t, node.Status.Update(newer, "failed", "", false))
	assert.False(t, node.Status.Update(run, "running", "", true))
	assert.Equal(t, dispatch.Parent{Phase: "failed", Generation: 1, IsJob: true}, node.asParent())
	assert.Equal(t, "failed", node.Status.Result())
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
