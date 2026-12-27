package internal

import (
	"encoding/json"
	"testing"

	"github.com/kitproj/kit/internal/types"
	"github.com/kitproj/kit/internal/verified/dispatch"
	"github.com/stretchr/testify/assert"
)

func TestTaskNodeMarshalStatus(t *testing.T) {
	node := &TaskNode{Status: dispatch.Status{Phase: "running", Message: "job running"}}
	payload, err := json.Marshal(node)
	if !assert.NoError(t, err) {
		return
	}
	assert.JSONEq(t, `{"name":"","task":{},"phase":"running","message":"job running"}`, string(payload))
}

func TestTaskNodeParentStatus(t *testing.T) {
	isBlocked := func(n *TaskNode) bool {
		parent := n.asParent()
		return dispatch.Blocked(parent.Phase, parent.IsJob)
	}
	service := types.Task{Ports: []types.Port{{}}}
	t.Run("service running", func(t *testing.T) {
		n := TaskNode{Status: dispatch.Status{Phase: "running"}, Task: service}
		assert.False(t, isBlocked(&n))
	})
	t.Run("service waiting", func(t *testing.T) {
		n := TaskNode{Status: dispatch.Status{Phase: "waiting"}, Task: service}
		assert.True(t, isBlocked(&n))
	})
	t.Run("service starting", func(t *testing.T) {
		n := TaskNode{Status: dispatch.Status{Phase: "starting"}, Task: service}
		assert.True(t, isBlocked(&n))
	})
	t.Run("service succeeded", func(t *testing.T) {
		n := TaskNode{Status: dispatch.Status{Phase: "succeeded"}, Task: service}
		assert.False(t, isBlocked(&n))
	})
	t.Run("service cancelled", func(t *testing.T) {
		n := TaskNode{Status: dispatch.Status{Phase: "cancelled"}, Task: service}
		assert.True(t, isBlocked(&n))
	})
	t.Run("service failed", func(t *testing.T) {
		n := TaskNode{Status: dispatch.Status{Phase: "failed"}, Task: service}
		assert.True(t, isBlocked(&n))
	})
	task := types.Task{}
	t.Run("task running", func(t *testing.T) {
		n := TaskNode{Status: dispatch.Status{Phase: "running"}, Task: task}
		assert.True(t, isBlocked(&n))
	})
	t.Run("task waiting", func(t *testing.T) {
		n := TaskNode{Status: dispatch.Status{Phase: "waiting"}, Task: task}
		assert.True(t, isBlocked(&n))
	})
	t.Run("task starting", func(t *testing.T) {
		n := TaskNode{Status: dispatch.Status{Phase: "starting"}, Task: task}
		assert.True(t, isBlocked(&n))
	})
	t.Run("task succeeded", func(t *testing.T) {
		n := TaskNode{Status: dispatch.Status{Phase: "succeeded"}, Task: task}
		assert.False(t, isBlocked(&n))
	})
	t.Run("task failed", func(t *testing.T) {
		n := TaskNode{Status: dispatch.Status{Phase: "failed"}, Task: task}
		assert.True(t, isBlocked(&n))
	})
}
