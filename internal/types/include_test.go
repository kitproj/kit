package types

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"
)

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(data), 0o644))
}

func load(t *testing.T, path string) (*Workflow, error) {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	wf := &Workflow{}
	require.NoError(t, yaml.UnmarshalStrict(data, wf))
	return wf, wf.ResolveIncludes(path)
}

func TestInclude_UnmarshalAndMarshal(t *testing.T) {
	wf := &Workflow{}
	require.NoError(t, yaml.UnmarshalStrict([]byte(`
includes:
  a: ./a
  b:
    file: ./b.yaml
    dir: .
    optional: true
`), wf))
	assert.Equal(t, Include{File: "./a"}, wf.Includes["a"])
	assert.Equal(t, Include{File: "./b.yaml", Dir: ".", Optional: true}, wf.Includes["b"])

	out, err := yaml.Marshal(wf)
	require.NoError(t, err)
	assert.Contains(t, string(out), "a: ./a\n")
	assert.Contains(t, string(out), "file: ./b.yaml")
}

func TestResolveIncludes(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "tasks.yaml")
	writeFile(t, root, `
includes:
  db: ./db
tasks:
  build:
    command: go build .
  up:
    dependencies: [db:migrate]
    default: true
`)
	writeFile(t, filepath.Join(dir, "db", "tasks.yaml"), `
env:
  A: file
  B: file
envfile: [.env]
semaphores:
  s: 1
volumes:
  - name: data
    hostPath:
      path: ./data
tasks:
  postgres:
    image: postgres:16
    watch: schema.sql
  local:
    image: ./image
  migrate:
    dependencies: [postgres, ":build"]
    command: ./migrate.sh
    env:
      B: task
    default: true
    lifecycle:
      onFailure: postgres
      onExit: ":build"
`)
	wf, err := load(t, root)
	require.NoError(t, err)
	dbDir := filepath.Join(dir, "db")

	assert.Len(t, wf.Tasks, 5)
	migrate := wf.Tasks["db:migrate"]
	assert.Equal(t, Strings{"db:postgres", "build"}, migrate.Dependencies)
	assert.Equal(t, "db:postgres", migrate.GetOnFailure())
	assert.Equal(t, "build", migrate.GetOnExit())
	assert.False(t, migrate.Default)
	assert.Equal(t, "db", migrate.Group)
	assert.Equal(t, dbDir, migrate.WorkingDir)
	assert.Equal(t, EnvVars{"A": "file", "B": "task"}, migrate.Env)
	assert.Equal(t, Envfile{".env"}, migrate.Envfile)
	assert.True(t, wf.Tasks["up"].Default)

	postgres := wf.Tasks["db:postgres"]
	assert.Equal(t, "", postgres.WorkingDir)
	assert.Equal(t, "postgres:16", postgres.Image)
	assert.Equal(t, Strings{filepath.Join(dbDir, "schema.sql")}, postgres.Watch)
	assert.Equal(t, Envfile{filepath.Join(dbDir, ".env")}, postgres.Envfile)
	assert.Equal(t, filepath.Join(dbDir, "image"), wf.Tasks["db:local"].Image)

	assert.Equal(t, map[string]int{"s": 1}, wf.Semaphores)
	assert.Equal(t, []Volume{{Name: "data", HostPath: HostPath{Path: filepath.Join(dbDir, "data")}}}, wf.Volumes)
}

func TestResolveIncludes_Dir(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "tasks.yaml")
	writeFile(t, root, `
includes:
  a:
    file: sub/a.yaml
    dir: .
`)
	writeFile(t, filepath.Join(dir, "sub", "a.yaml"), `
tasks:
  x:
    command: ls
    workingDir: work
`)
	wf, err := load(t, root)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "work"), wf.Tasks["a:x"].WorkingDir)
}

func TestResolveIncludes_Nested(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "tasks.yaml")
	writeFile(t, root, "includes:\n  a: a/tasks.yaml\n")
	writeFile(t, filepath.Join(dir, "a", "tasks.yaml"), "includes:\n  b: b/tasks.yaml\n")
	writeFile(t, filepath.Join(dir, "a", "b", "tasks.yaml"), `
tasks:
  x:
    command: ls
  z:
    dependencies: [x]
`)
	wf, err := load(t, root)
	require.NoError(t, err)
	assert.Equal(t, Strings{"a:b:x"}, wf.Tasks["a:b:z"].Dependencies)
	assert.Equal(t, "a:b", wf.Tasks["a:b:x"].Group)
	assert.Equal(t, filepath.Join(dir, "a", "b"), wf.Tasks["a:b:x"].WorkingDir)
}

func TestResolveIncludes_SameFileTwice(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "tasks.yaml")
	writeFile(t, root, "includes:\n  a: lib.yaml\n  b: lib.yaml\n")
	writeFile(t, filepath.Join(dir, "lib.yaml"), "tasks:\n  x:\n    command: ls\n")
	wf, err := load(t, root)
	require.NoError(t, err)
	assert.Contains(t, wf.Tasks, "a:x")
	assert.Contains(t, wf.Tasks, "b:x")
}

func TestResolveIncludes_Errors(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		err   string
	}{
		{"cycle", map[string]string{
			"tasks.yaml":   "includes:\n  a: a/tasks.yaml\n",
			"a/tasks.yaml": "includes:\n  root: ../tasks.yaml\n",
		}, "include cycle"},
		{"missing", map[string]string{"tasks.yaml": "includes:\n  a: missing.yaml\n"}, "no such file"},
		{"clash", map[string]string{
			"tasks.yaml": "includes:\n  a: a.yaml\ntasks:\n  a:x:\n    command: ls\n",
			"a.yaml":     "tasks:\n  x:\n    command: ls\n",
		}, `task "a:x" is defined more than once`},
		{"bad namespace", map[string]string{"tasks.yaml": "includes:\n  a:b: a.yaml\n"}, "namespace"},
		{"colon task", map[string]string{
			"tasks.yaml": "includes:\n  a: a.yaml\n",
			"a.yaml":     "tasks:\n  \":x\":\n    command: ls\n",
		}, "must not start with"},
		{"semaphore", map[string]string{
			"tasks.yaml": "includes:\n  a: a.yaml\nsemaphores:\n  s: 1\n",
			"a.yaml":     "semaphores:\n  s: 2\n",
		}, `semaphore "s"`},
		{"volume", map[string]string{
			"tasks.yaml": "includes:\n  a: a.yaml\nvolumes:\n  - name: v\n    hostPath:\n      path: /x\n",
			"a.yaml":     "volumes:\n  - name: v\n    hostPath:\n      path: /y\n",
		}, `volume "v"`},
		{"bad yaml", map[string]string{
			"tasks.yaml": "includes:\n  a: a.yaml\n",
			"a.yaml":     "tasks: [\n",
		}, "failed to parse"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, data := range tt.files {
				writeFile(t, filepath.Join(dir, name), data)
			}
			_, err := load(t, filepath.Join(dir, "tasks.yaml"))
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.err)
		})
	}
}

func TestResolveIncludes_Optional(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "tasks.yaml")
	writeFile(t, root, "includes:\n  a:\n    file: missing.yaml\n    optional: true\n")
	wf, err := load(t, root)
	require.NoError(t, err)
	assert.Empty(t, wf.Tasks)
}
