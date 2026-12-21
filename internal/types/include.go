package types

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"sigs.k8s.io/yaml"
)

// Include is another workflow file to include. Its tasks get the prefix "<namespace>:".
type Include struct {
	// The path to the workflow file, or to a directory that contains tasks.yaml. Relative to the directory of the file that includes it.
	File string `json:"file"`
	// The working directory for the included tasks. Relative to the directory of the file that includes it. Defaults to the directory of the included file.
	Dir string `json:"dir,omitempty"`
	// If true, a missing file is not an error.
	Optional bool `json:"optional,omitempty"`
}

// UnmarshalJSON accepts a path (short form) or an object (long form).
func (i *Include) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		*i = Include{}
		return json.Unmarshal(data, &i.File)
	}
	type include Include
	return json.Unmarshal(data, (*include)(i))
}

// MarshalJSON writes the short form when only the file is set.
func (i Include) MarshalJSON() ([]byte, error) {
	if i.Dir == "" && !i.Optional {
		return json.Marshal(i.File)
	}
	type include Include
	return json.Marshal(include(i))
}

// ResolveIncludes reads the included files of the workflow at path, and merges their tasks, volumes and semaphores into the workflow.
func (w *Workflow) ResolveIncludes(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	return w.include(w, "", filepath.Dir(path), []string{abs})
}

// include merges the includes of src (a file in directory fileDir) into w. The tasks of src already have the prefix.
func (w *Workflow) include(src *Workflow, prefix, fileDir string, chain []string) error {
	namespaces := make([]string, 0, len(src.Includes))
	for ns := range src.Includes {
		namespaces = append(namespaces, ns)
	}
	sort.Strings(namespaces)
	for _, ns := range namespaces {
		inc := src.Includes[ns]
		if ns == "" || strings.Contains(ns, ":") {
			return fmt.Errorf("include %q: namespace must not be empty or contain \":\"", ns)
		}
		if inc.File == "" {
			return fmt.Errorf("include %q: file is required", ns)
		}
		file := joinPath(fileDir, inc.File)
		if stat, err := os.Stat(file); err == nil && stat.IsDir() {
			file = filepath.Join(file, "tasks.yaml")
		}
		abs, err := filepath.Abs(file)
		if err != nil {
			return err
		}
		for _, f := range chain {
			if f == abs {
				return fmt.Errorf("include cycle: %s -> %s", strings.Join(chain, " -> "), abs)
			}
		}
		data, err := os.ReadFile(file)
		if err != nil {
			if inc.Optional && errors.Is(err, os.ErrNotExist) {
				continue
			}
			return fmt.Errorf("include %q: %w", ns, err)
		}
		child := &Workflow{}
		if err := yaml.UnmarshalStrict(data, child); err != nil {
			return fmt.Errorf("include %q: failed to parse %s: %w", ns, file, err)
		}
		dir := filepath.Dir(file)
		if inc.Dir != "" {
			dir = joinPath(fileDir, inc.Dir)
		}
		childPrefix := prefix + ns + ":"
		if err := w.mergeTasks(child, childPrefix, dir); err != nil {
			return fmt.Errorf("include %q: %w", ns, err)
		}
		if err := w.mergeResources(child, dir); err != nil {
			return fmt.Errorf("include %q: %w", ns, err)
		}
		if err := w.include(child, childPrefix, filepath.Dir(file), append(chain[:len(chain):len(chain)], abs)); err != nil {
			return err
		}
	}
	return nil
}

// mergeTasks adds the tasks of child to w, with the prefix, and with paths relative to dir.
func (w *Workflow) mergeTasks(child *Workflow, prefix, dir string) error {
	rename := func(name string) string {
		if strings.HasPrefix(name, ":") {
			return name[1:]
		}
		return prefix + name
	}
	if w.Tasks == nil {
		w.Tasks = Tasks{}
	}
	for name, task := range child.Tasks {
		if strings.HasPrefix(name, ":") {
			return fmt.Errorf("task name %q must not start with \":\"", name)
		}
		full := prefix + name
		if _, ok := w.Tasks[full]; ok {
			return fmt.Errorf("task %q is defined more than once", full)
		}
		var dependencies Strings
		for _, d := range task.Dependencies {
			dependencies = append(dependencies, rename(d))
		}
		task.Dependencies = dependencies
		if task.Lifecycle != nil {
			lifecycle := *task.Lifecycle
			if lifecycle.OnSuccess != "" {
				lifecycle.OnSuccess = rename(lifecycle.OnSuccess)
			}
			if lifecycle.OnFailure != "" {
				lifecycle.OnFailure = rename(lifecycle.OnFailure)
			}
			if lifecycle.OnExit != "" {
				lifecycle.OnExit = rename(lifecycle.OnExit)
			}
			task.Lifecycle = &lifecycle
		}
		task.Default = false
		if task.Group == "" {
			task.Group = strings.TrimSuffix(prefix, ":")
		}
		// the env of the included file applies to its tasks; the task's own env wins
		if len(child.Env) > 0 {
			env := EnvVars{}
			for k, v := range child.Env {
				env[k] = v
			}
			for k, v := range task.Env {
				env[k] = v
			}
			task.Env = env
		}
		if err := task.relocate(dir, child.Envfile); err != nil {
			return fmt.Errorf("task %q: %w", full, err)
		}
		w.Tasks[full] = task
	}
	return nil
}

// relocate makes the relative paths of the task relative to dir. fileEnvfile is the envfile of the included file, relative to dir.
func (t *Task) relocate(dir string, fileEnvfile Envfile) error {
	if t.Log != "" {
		t.Log = joinPath(dir, t.Log)
	}
	if t.Image == "" {
		// host and Kubernetes tasks: watch, targets, envfile and manifests are relative to the working directory
		t.WorkingDir = joinPath(dir, t.WorkingDir)
		var envfile Envfile
		for _, e := range fileEnvfile {
			rel, err := relPath(t.WorkingDir, joinPath(dir, e))
			if err != nil {
				return err
			}
			envfile = append(envfile, rel)
		}
		if envfile != nil {
			t.Envfile = append(envfile, t.Envfile...)
		}
		return nil
	}
	// container tasks: the working directory is in the container, so do not change it
	if strings.HasPrefix(t.Image, ".") {
		t.Image = joinPath(dir, t.Image)
	}
	if t.WorkingDir == "" {
		t.Watch = joinPaths(dir, t.Watch)
		t.Targets = joinPaths(dir, t.Targets)
		t.Envfile = Envfile(joinPaths(dir, Strings(t.Envfile)))
		if fileEnvfile != nil {
			t.Envfile = append(Envfile(joinPaths(dir, Strings(fileEnvfile))), t.Envfile...)
		}
	}
	return nil
}

// mergeResources adds the volumes and semaphores of child to w.
func (w *Workflow) mergeResources(child *Workflow, dir string) error {
	for _, v := range child.Volumes {
		if v.HostPath.Path != "" {
			v.HostPath.Path = joinPath(dir, v.HostPath.Path)
		}
		found := false
		for _, existing := range w.Volumes {
			if existing.Name == v.Name {
				if existing != v {
					return fmt.Errorf("volume %q is defined more than once with different values", v.Name)
				}
				found = true
			}
		}
		if !found {
			w.Volumes = append(w.Volumes, v)
		}
	}
	for name, size := range child.Semaphores {
		if existing, ok := w.Semaphores[name]; ok {
			if existing != size {
				return fmt.Errorf("semaphore %q is defined more than once with different sizes", name)
			}
			continue
		}
		if w.Semaphores == nil {
			w.Semaphores = map[string]int{}
		}
		w.Semaphores[name] = size
	}
	return nil
}

// joinPath joins dir and path, unless path is absolute.
//
//lean:may_panic
func joinPath(dir, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(dir, path)
}

//lean:may_panic
func joinPaths(dir string, paths Strings) Strings {
	var out Strings
	for _, p := range paths {
		out = append(out, joinPath(dir, p))
	}
	return out
}

// relPath returns target relative to base.
func relPath(base, target string) (string, error) {
	absBase, err := filepath.Abs(base)
	if err != nil {
		return "", err
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	return filepath.Rel(absBase, absTarget)
}
