package internal

import (
	"bytes"
	"context"
	"log"
	"testing"

	"github.com/kitproj/kit/internal/types"
	"github.com/stretchr/testify/assert"
)

func TestUpToDate(t *testing.T) {
	check := func(task types.Task, spec types.Spec) (bool, string, string) {
		out := &bytes.Buffer{}
		ok, reason := upToDate(context.Background(), task, spec, out, log.New(out, "", 0))
		return ok, reason, out.String()
	}

	t.Run("No checks", func(t *testing.T) {
		ok, _, _ := check(types.Task{}, types.Spec{})
		assert.False(t, ok)
	})
	t.Run("Status exits with 0", func(t *testing.T) {
		ok, reason, _ := check(types.Task{Status: "true"}, types.Spec{})
		assert.True(t, ok)
		assert.Equal(t, "status check passed", reason)
	})
	t.Run("Status exits with 1", func(t *testing.T) {
		ok, _, out := check(types.Task{Status: "exit 1"}, types.Spec{})
		assert.False(t, ok)
		assert.Contains(t, out, "status check failed: exit status 1")
	})
	t.Run("Status is one script", func(t *testing.T) {
		ok, _, _ := check(types.Task{Status: "true && false"}, types.Spec{})
		assert.False(t, ok)
	})
	t.Run("Status uses the working directory", func(t *testing.T) {
		ok, _, _ := check(types.Task{WorkingDir: "testdata", Status: "test -f marker"}, types.Spec{})
		assert.True(t, ok)
	})
	t.Run("Status uses the task and workflow environment", func(t *testing.T) {
		task := types.Task{
			Env:    types.EnvVars{"A": "1"},
			Status: `test "$A$B" = 12`,
		}
		ok, _, _ := check(task, types.Spec{Env: types.EnvVars{"B": "2"}})
		assert.True(t, ok)
	})
	t.Run("Status output goes to the task output", func(t *testing.T) {
		_, _, out := check(types.Task{Status: "echo checking"}, types.Spec{})
		assert.Contains(t, out, "checking")
	})
	t.Run("Targets up to date, no status", func(t *testing.T) {
		ok, reason, _ := check(types.Task{Targets: types.Strings{"testdata"}}, types.Spec{})
		assert.True(t, ok)
		assert.Equal(t, "targets up to date", reason)
	})
	t.Run("Targets up to date, status fails", func(t *testing.T) {
		ok, _, _ := check(types.Task{Targets: types.Strings{"testdata"}, Status: "false"}, types.Spec{})
		assert.False(t, ok)
	})
	t.Run("Targets missing, so status does not run", func(t *testing.T) {
		ok, _, out := check(types.Task{Targets: types.Strings{"missing"}, Status: "echo ran"}, types.Spec{})
		assert.False(t, ok)
		assert.NotContains(t, out, "ran")
	})
	t.Run("Cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		out := &bytes.Buffer{}
		ok, _ := upToDate(ctx, types.Task{Status: "true"}, types.Spec{}, out, log.New(out, "", 0))
		assert.False(t, ok)
	})
}
