package types

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"sigs.k8s.io/yaml"
)

func TestTaskType(t *testing.T) {
	for _, tt := range []struct {
		in            string
		want          TaskType
		restartPolicy string
	}{
		{"Service", TaskTypeService, "Always"},
		{"service", TaskTypeService, "Always"},
		{"SERVICE", TaskTypeService, "Always"},
		{"Job", TaskTypeJob, "Never"},
		{"job", TaskTypeJob, "Never"},
	} {
		t.Run(tt.in, func(t *testing.T) {
			var wf Workflow
			err := yaml.UnmarshalStrict([]byte("tasks:\n  t:\n    type: "+tt.in+"\n    command: [sleep, '30']\n"), &wf)
			assert.NoError(t, err)
			task := wf.Tasks["t"]
			assert.Equal(t, tt.want, task.GetType())
			assert.Equal(t, tt.restartPolicy, task.GetRestartPolicy())
		})
	}
	t.Run("Unknown", func(t *testing.T) {
		var wf Workflow
		err := yaml.UnmarshalStrict([]byte("tasks:\n  t:\n    type: daemon\n"), &wf)
		assert.ErrorContains(t, err, `invalid task type "daemon": must be "service" or "job"`)
	})
	t.Run("Null", func(t *testing.T) {
		var wf Workflow
		err := yaml.UnmarshalStrict([]byte("tasks:\n  t:\n    type:\n"), &wf)
		assert.NoError(t, err)
		task := wf.Tasks["t"]
		assert.Equal(t, TaskTypeJob, task.GetType())
	})
	t.Run("StructLiteral", func(t *testing.T) {
		task := Task{Type: "service"}
		assert.Equal(t, TaskTypeService, task.GetType())
		task = Task{Type: "job", Ports: Ports{{ContainerPort: 8080}}}
		assert.Equal(t, TaskTypeJob, task.GetType())
	})
}
