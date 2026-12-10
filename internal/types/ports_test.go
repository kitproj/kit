package types

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"sigs.k8s.io/yaml"
)

func TestPorts_UnmarshalJSON(t *testing.T) {
	t.Run("Int", func(t *testing.T) {
		var p Ports
		assert.NoError(t, json.Unmarshal([]byte(`8080`), &p))
		assert.Equal(t, Ports{{ContainerPort: 8080}}, p)
	})
	for _, in := range []string{`0`, `-1`, `65536`, `70000`} {
		t.Run("IntOutOfRange"+in, func(t *testing.T) {
			var p Ports
			assert.EqualError(t, json.Unmarshal([]byte(in), &p), "invalid port "+in+": must be between 1 and 65535")
			assert.Empty(t, p)
		})
	}
	t.Run("IntBounds", func(t *testing.T) {
		var p Ports
		assert.NoError(t, json.Unmarshal([]byte(`1`), &p))
		assert.NoError(t, json.Unmarshal([]byte(`65535`), &p))
		assert.Equal(t, Ports{{ContainerPort: 1}, {ContainerPort: 65535}}, p)
	})
	t.Run("Null", func(t *testing.T) {
		var wf Workflow
		assert.NoError(t, yaml.UnmarshalStrict([]byte("tasks:\n  web:\n    command: [sleep, '30']\n    ports:\n"), &wf))
		task := wf.Tasks["web"]
		assert.Empty(t, task.Ports)
		assert.Equal(t, TaskTypeJob, task.GetType())
		assert.Nil(t, task.GetReadinessProbe())
	})
}
