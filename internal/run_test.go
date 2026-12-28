package internal

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kitproj/kit/internal/types"
	"github.com/stretchr/testify/assert"
)

func TestRunSubgraph(t *testing.T) {
	setup := func(t *testing.T) (context.Context, context.CancelFunc, *log.Logger, *bytes.Buffer) {
		ctx, cancel := context.WithCancel(context.Background())
		buffer := &bytes.Buffer{}
		out := funcWriter(func(i []byte) (int, error) {
			t.Log(strings.TrimSuffix(string(i), "\n"))
			return buffer.Write(i)
		})
		logger := log.New(out, "", 0)
		t.Cleanup(buffer.Reset)
		return ctx, cancel, logger, buffer

	}

	setupTerminal := func(t *testing.T) *bytes.Buffer {
		buffer := &bytes.Buffer{}
		previousWriter := terminalWriter
		previousIsTerminal := isTerminalWriter
		terminalWriter = buffer
		isTerminalWriter = func(io.Writer) bool { return true }
		t.Cleanup(func() {
			terminalWriter = previousWriter
			isTerminalWriter = previousIsTerminal
		})
		return buffer
	}

	t.Run("No tasks", func(t *testing.T) {
		ctx, cancel, logger, _ := setup(t)
		defer cancel()
		err := RunSubgraph(ctx, cancel, 0, false, logger, &types.Workflow{}, nil, nil)
		assert.NoError(t, err)
	})

	t.Run("Task not found", func(t *testing.T) {
		ctx, cancel, logger, _ := setup(t)
		defer cancel()
		err := RunSubgraph(ctx, cancel, 0, false, logger, &types.Workflow{}, []string{"job"}, nil)
		assert.EqualError(t, err, "task \"job\" not found in workflow")
	})

	t.Run("Skipped task not found", func(t *testing.T) {
		ctx, cancel, logger, _ := setup(t)
		defer cancel()
		err := RunSubgraph(ctx, cancel, 0, false, logger, &types.Workflow{}, nil, []string{"job"})
		assert.EqualError(t, err, "skipped task \"job\" not found in workflow")
	})

	t.Run("Invalid task", func(t *testing.T) {
		ctx, cancel, logger, _ := setup(t)
		defer cancel()
		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"job": {Command: []string{"echo"}, Sh: "echo hello"},
			},
		}
		err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"job"}, nil)
		assert.EqualError(t, err, "task \"job\" is invalid: only one of command or sh is allowed")
	})

	t.Run("Single successful job", func(t *testing.T) {
		ctx, cancel, logger, _ := setup(t)
		defer cancel()
		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"job": {Command: []string{"true"}},
			},
		}
		err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"job"}, nil)
		assert.NoError(t, err)
	})

	t.Run("Single failing job", func(t *testing.T) {
		ctx, cancel, logger, _ := setup(t)
		defer cancel()
		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"job": {Command: []string{"false"}},
			},
		}
		err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"job"}, nil)
		assert.EqualError(t, err, "failed tasks: [job]")
	})

	t.Run("Status check passes, so the job is skipped and its dependant runs", func(t *testing.T) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()
		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"job":       {Command: []string{"false"}, Status: "true"},
				"dependant": {Command: []string{"true"}, Dependencies: []string{"job"}},
			},
		}
		err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"dependant"}, nil)
		assert.NoError(t, err)
		assert.Contains(t, buffer.String(), "status check passed")
	})

	t.Run("Status check fails, so the job runs", func(t *testing.T) {
		ctx, cancel, logger, _ := setup(t)
		defer cancel()
		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"job": {Command: []string{"false"}, Status: "exit 1"},
			},
		}
		err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"job"}, nil)
		assert.EqualError(t, err, "failed tasks: [job]")
	})

	t.Run("Single running service", func(t *testing.T) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"service": {Command: []string{"sleep", "30"}, Ports: []types.Port{{}}},
			},
		}
		// services block until they are ready, so we must run them in in a goroutine
		wg := &sync.WaitGroup{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"service"}, nil)
			assert.NoError(t, err)
		}()

		sleep(t)

		cancel()

		wg.Wait()

		assert.Contains(t, buffer.String(), "[service] (starting)")
	})

	t.Run("Single failing service", func(t *testing.T) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"service": {Command: []string{"false"}, Ports: []types.Port{{}}},
			},
		}
		// services block until they are ready, so we must run  them in in a goroutine
		wg := &sync.WaitGroup{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"service"}, nil)
			assert.EqualError(t, err, "failed tasks: [service]")
		}()

		sleep(t)
		cancel()

		wg.Wait()

		assert.Contains(t, buffer.String(), "[service] (failed) exit status 1")
	})

	t.Run("Logging to file", func(t *testing.T) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"job": {Command: []string{"echo", "hello"}, Log: "test.log"},
			},
		}
		err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"job"}, nil)
		assert.NoError(t, err)
		assert.NotContains(t, buffer.String(), "hello")
		assert.Contains(t, buffer.String(), "[job] (succeeded)")

		// check file is written
		file, err := os.ReadFile("test.log")
		assert.NoError(t, err)
		assert.Equal(t, "hello\n", string(file))
	})

	t.Run("Scheduled task twice", func(t *testing.T) {
		ctx, cancel, logger, _ := setup(t)
		defer cancel()

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"job": {Command: []string{"true"}},
			},
		}
		wg := &sync.WaitGroup{}
		wg.Add(1)
		go func() {
			defer wg.Done()

			err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"job", "job"}, nil)
			assert.NoError(t, err)
		}()

		sleep(t)
		cancel()

		wg.Wait()
	})

	t.Run("Restart job by modifying watched file", func(t *testing.T) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"job": {Command: []string{"sh", "-c", `
set -eu
echo "hello"
sleep 30
`}, Watch: []string{"testdata/marker"},
				},
				"service": {Command: []string{"sleep", "30"}, Ports: []types.Port{{}}},
			},
		}

		wg := &sync.WaitGroup{}
		wg.Add(1)
		go func() {
			defer wg.Done()

			err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"job", "service"}, nil)
			assert.NoError(t, err)
		}()

		sleep(t)

		// modify watched file
		err := os.WriteFile("testdata/marker", nil, 0644)
		assert.NoError(t, err)

		sleep(t)

		cancel()
		wg.Wait()

		// we should see restart being logged
		assert.Contains(t, buffer.String(), "[job] testdata/marker changed, re-running")

		// we should see "running job" printed twice
		count := 0
		logs := strings.Split(buffer.String(), "\n")
		for _, x := range logs {
			if strings.Contains(x, "hello") {
				count++
			}
		}

		assert.Equal(t, 2, count)
	})

	t.Run("Restart service by modifying watched file", func(t *testing.T) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"service": {
					Command: []string{"sh", "-c", `
echo "hello"
sleep 30
`},
					Watch: []string{"testdata/marker"},
					Ports: []types.Port{{}},
				},
			},
		}

		wg := &sync.WaitGroup{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"service"}, nil)
			assert.NoError(t, err)
		}()

		sleep(t)

		// modify watched file
		err := os.WriteFile("testdata/marker", nil, 0644)
		assert.NoError(t, err)

		sleep(t)

		cancel()

		wg.Wait()

		// we should see restart being logged
		assert.Contains(t, buffer.String(), "[service] testdata/marker changed, re-running")

		// we should see "running service" printed twice
		count := 0
		logs := strings.Split(buffer.String(), "\n")
		for _, x := range logs {
			if strings.Contains(x, "hello") {
				count++
			}
		}
	})

	t.Run("Changing jobs watched file re-runs job and downstream service", func(t *testing.T) {
		ctx, cancel, logger, _ := setup(t)
		defer cancel()

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"job": {Command: []string{"sh", "-c", `
set -eu
echo "hello"
`}, Watch: []string{"testdata/marker"},
				},
				"service": {Command: []string{"sh", "-c", `
echo "gutten tag"
sleep 30
`}, Dependencies: []string{"job"}, Ports: []types.Port{{}},
				},
			},
		}

		wg := &sync.WaitGroup{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"service"}, nil)
			assert.NoError(t, err)
		}()

		sleep(t)

		// modify the watched file
		err := os.WriteFile("testdata/marker", nil, 0644)
		assert.NoError(t, err)

		sleep(t)
		cancel()

		wg.Wait()

	})

	t.Run("Restart job by modifying file in watched subdirectory", func(t *testing.T) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()

		// Create subdirectory and file for testing
		err := os.MkdirAll("testdata/subdir", 0755)
		assert.NoError(t, err)
		err = os.WriteFile("testdata/subdir/nested", []byte("initial"), 0644)
		assert.NoError(t, err)

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"job": {Command: []string{"sh", "-c", `
set -eu
echo "hello from job"
sleep 30
`}, Watch: []string{"testdata"}, // Watch the parent directory
				},
			},
		}

		wg := &sync.WaitGroup{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"job"}, nil)
			assert.NoError(t, err)
		}()

		sleep(t)

		// Modify file in subdirectory - should trigger restart due to recursive watching
		err = os.WriteFile("testdata/subdir/nested", []byte("modified"), 0644)
		assert.NoError(t, err)

		sleep(t)

		cancel()
		wg.Wait()

		// We should see the restart triggered by the nested file change
		assert.Contains(t, buffer.String(), "testdata/subdir/nested changed, re-running")

		// Count how many times "hello from job" appears (should be 2)
		count := 0
		for _, line := range strings.Split(buffer.String(), "\n") {
			if strings.Contains(line, "hello from job") {
				count++
			}
		}
		assert.Equal(t, 2, count)
	})

	// Two tasks share a semaphore or a mutex, so one of them waits for it when
	// the workflow is cancelled. The one that waits did not fail.
	for _, tc := range []struct {
		name string
		set  func(*types.Task)
	}{
		{"semaphore", func(task *types.Task) { task.Semaphore = "cancelled-while-waiting" }},
		{"mutex", func(task *types.Task) { task.Mutex = "cancelled-while-waiting" }},
	} {
		t.Run("Cancelled while waiting for a "+tc.name, func(t *testing.T) {
			ctx, cancel, logger, buffer := setup(t)
			defer cancel()

			task := types.Task{Command: []string{"sleep", "30"}}
			tc.set(&task)
			wf := &types.Workflow{
				Semaphores: map[string]int{"cancelled-while-waiting": 1},
				Tasks:      map[string]types.Task{"a": task, "b": task},
			}

			done := make(chan error, 1)
			go func() {
				done <- RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"a", "b"}, nil)
			}()
			sleep(t)
			cancel()
			assert.NoError(t, <-done)
			assert.NotContains(t, buffer.String(), "(failed)")
			// neither the one that ran nor the one that waited
			assert.Contains(t, buffer.String(), "[a] (cancelled)")
			assert.Contains(t, buffer.String(), "[b] (cancelled)")
		})
	}

	// A change of a watched file replaces a run that waits for a semaphore. If
	// the replaced run failed, kit could stop the workflow.
	t.Run("Replaced while waiting for a semaphore", func(t *testing.T) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()

		wf := &types.Workflow{
			Semaphores: map[string]int{"s": 1},
			Tasks: map[string]types.Task{
				"hold": {Command: []string{"sleep", "1"}, Semaphore: "s"},
				"pre":  {Command: []string{"sleep", "0.2"}},
				// it waits after hold has the semaphore
				"wait": {Command: []string{"echo", "waited"}, Semaphore: "s", Dependencies: []string{"pre"}, Watch: []string{"testdata/marker"}},
			},
		}

		done := make(chan error, 1)
		go func() {
			done <- RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"hold", "wait"}, nil)
		}()
		time.Sleep(500 * time.Millisecond)
		assert.NoError(t, os.WriteFile("testdata/marker", nil, 0644))

		assert.NoError(t, <-done)
		assert.Contains(t, buffer.String(), "[wait] testdata/marker changed, re-running")
		assert.Contains(t, buffer.String(), "waited")
		assert.NotContains(t, buffer.String(), "(failed)")
	})

	t.Run("Service without ports is running", func(t *testing.T) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"service": {Command: []string{"sleep", "30"}, Type: types.TaskTypeService},
			},
		}
		wg := &sync.WaitGroup{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"service"}, nil)
			assert.NoError(t, err)
		}()

		sleep(t)
		cancel()

		wg.Wait()

		assert.Contains(t, buffer.String(), "[service] (running)")
	})

	t.Run("Job fails while service running", func(t *testing.T) {
		ctx, cancel, logger, _ := setup(t)
		defer cancel()

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"job":     {Command: []string{"false"}},
				"service": {Command: []string{"sleep", "30"}, Ports: []types.Port{{}}},
			},
		}
		wg := &sync.WaitGroup{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"job", "service"}, nil)
			assert.EqualError(t, err, "failed tasks: [job]")
		}()

		sleep(t)
		cancel()

		wg.Wait()
	})

	t.Run("All requested jobs succeed", func(t *testing.T) {
		ctx, cancel, logger, _ := setup(t)
		defer cancel()

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"job": {Command: []string{"true"}},
			},
		}
		err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"job"}, nil)
		assert.NoError(t, err)
	})

	// Kit skips the parents, so all of them are done at almost the same time,
	// and most of their events come after the child started. The child must
	// start once. The runs differ, so look at more than one. With one CPU the
	// events come one by one, and this test finds nothing.
	t.Run("A child of many parents starts once", func(t *testing.T) {
		for range 20 {
			ctx, cancel, logger, buffer := setup(t)
			parents := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
			wf := &types.Workflow{Tasks: map[string]types.Task{
				"child": {Command: []string{"sleep", "0.02"}, Dependencies: parents},
			}}
			for _, name := range parents {
				wf.Tasks[name] = types.Task{Command: []string{"true"}}
			}
			err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"child"}, parents)
			cancel()
			assert.NoError(t, err)
			assert.Equal(t, 1, strings.Count(buffer.String(), "[child] (waiting)"))
		}
	})

	// The file of a changes while the hook of its first run is not done yet, so
	// the second run waits for it. Then b, the last job, ends. Kit accepted the
	// change, so it must not exit with the result of the first run of a.
	t.Run("Kit does not exit before a changed task runs again", func(t *testing.T) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()
		dir := t.TempDir()
		input, runs := dir+"/input", dir+"/runs"
		assert.NoError(t, os.WriteFile(input, []byte("old"), 0644))
		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"a": {
					Sh:            "cat " + input + " >> " + runs,
					Watch:         []string{input},
					RestartPolicy: "Never",
					Lifecycle:     &types.Lifecycle{OnSuccess: "hook"},
				},
				"b":    {Sh: "sleep 0.8", RestartPolicy: "Never"},
				"hook": {Sh: "sleep 1.5"},
			},
		}
		go func() {
			time.Sleep(300 * time.Millisecond)
			_ = os.WriteFile(input, []byte("new"), 0644)
		}()
		err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"a", "b"}, nil)
		assert.NoError(t, err)
		assert.Contains(t, buffer.String(), "changed, re-running")
		got, err := os.ReadFile(runs)
		assert.NoError(t, err)
		assert.Equal(t, "oldnew", string(got))
	})

	// A job that always restarts has a new run soon after each success. Its
	// children must start before that.
	t.Run("The child of a job that always restarts", func(t *testing.T) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()
		stop := time.AfterFunc(10*time.Second, cancel)
		defer stop.Stop()
		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"poll":  {Command: []string{"true"}, RestartPolicy: "Always"},
				"child": {Command: []string{"echo", "hello"}, Dependencies: []string{"poll"}},
			},
		}
		start := time.Now()
		err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"child"}, nil)
		assert.NoError(t, err)
		assert.Contains(t, buffer.String(), "[child] (succeeded)")
		// the parent restarts after 3 seconds, and the child does not wait for it
		assert.Less(t, time.Since(start), 3*time.Second)
	})

	// The file of a failed service changes while its hook runs, and kit exits
	// before the new run starts. The last result of the service is a failure.
	t.Run("A new run that did not start does not hide a failure", func(t *testing.T) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()
		input := t.TempDir() + "/input"
		assert.NoError(t, os.WriteFile(input, nil, 0644))
		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"service": {
					Type:      types.TaskTypeService,
					Sh:        "sleep 0.3; exit 1",
					Watch:     []string{input},
					Lifecycle: &types.Lifecycle{OnFailure: "hook"},
				},
				"job":  {Sh: "sleep 1.2", Dependencies: []string{"service"}},
				"hook": {Sh: "sleep 2"},
			},
		}
		go func() {
			time.Sleep(600 * time.Millisecond)
			_ = os.WriteFile(input, []byte("new"), 0644)
		}()
		err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"job"}, nil)
		assert.Contains(t, buffer.String(), "changed, re-running")
		assert.EqualError(t, err, "failed tasks: [service]")
	})

	t.Run("Kit waits for each requested job", func(t *testing.T) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"fast": {Command: []string{"true"}},
				"slow": {Command: []string{"sh", "-c", "sleep 0.5; echo finished"}},
			},
		}
		err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"fast", "slow"}, nil)
		assert.NoError(t, err)
		assert.Contains(t, buffer.String(), "finished")
	})

	t.Run("Successful job updates terminal title and rings bell", func(t *testing.T) {
		ctx, cancel, logger, _ := setup(t)
		defer cancel()
		terminal := setupTerminal(t)

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"job": {Command: []string{"true"}},
			},
		}
		err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"job"}, nil)
		assert.NoError(t, err)
		assert.Contains(t, terminal.String(), ": done\033\\")
		assert.Contains(t, terminal.String(), "\a")
	})

	t.Run("Ready service updates terminal title and rings bell", func(t *testing.T) {
		ctx, cancel, logger, _ := setup(t)
		defer cancel()
		terminal := setupTerminal(t)

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"service": {Command: []string{"sleep", "30"}, Type: types.TaskTypeService},
			},
		}
		wg := &sync.WaitGroup{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"service"}, nil)
			assert.NoError(t, err)
		}()

		sleep(t)
		cancel()
		wg.Wait()

		assert.Contains(t, terminal.String(), ": ready\033\\")
		assert.Contains(t, terminal.String(), "\a")
	})

	t.Run("Failed job updates terminal title and rings bell", func(t *testing.T) {
		ctx, cancel, logger, _ := setup(t)
		defer cancel()
		terminal := setupTerminal(t)

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"job": {Command: []string{"false"}},
			},
		}
		err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"job"}, nil)
		assert.EqualError(t, err, "failed tasks: [job]")
		assert.Contains(t, terminal.String(), ": failed (job)\033\\")
		assert.Contains(t, terminal.String(), "\a")
	})

	t.Run("Ready message printed only once when service stays running", func(t *testing.T) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"service": {Command: []string{"sleep", "30"}, Type: types.TaskTypeService},
			},
		}
		wg := &sync.WaitGroup{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"service"}, nil)
			assert.NoError(t, err)
		}()

		sleep(t)
		cancel()
		wg.Wait()

		// The ready message should appear exactly once
		count := strings.Count(buffer.String(), "🔵 all requested tasks are running:")
		assert.Equal(t, 1, count)
	})

	t.Run("Running list prints the host port of a container-port-only service", func(t *testing.T) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()

		l, err := net.Listen("tcp", "localhost:0")
		assert.NoError(t, err)
		defer l.Close()
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				_ = c.Close()
			}
		}()
		port := uint16(l.Addr().(*net.TCPAddr).Port)

		// ports: N gives a container port and no host port
		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"web": {
					Command:        []string{"sleep", "30"},
					Ports:          types.Ports{{ContainerPort: port}},
					ReadinessProbe: &types.Probe{TCPSocket: &types.TCPSocketAction{Port: port}, InitialDelaySeconds: 1, PeriodSeconds: 1},
				},
			},
		}
		wg := &sync.WaitGroup{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"web"}, nil)
			assert.NoError(t, err)
		}()

		time.Sleep(3 * time.Second)
		cancel()
		wg.Wait()

		assert.Contains(t, buffer.String(), fmt.Sprintf(" - web: http://localhost:%d\n", port))
		assert.NotContains(t, buffer.String(), "http://localhost:0")
	})

	t.Run("Lower-case service type is a service", func(t *testing.T) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"svc":   {Command: []string{"sleep", "30"}, Type: "service"},
				"child": {Command: []string{"echo", "child ran"}, Dependencies: []string{"svc"}},
			},
		}
		wg := &sync.WaitGroup{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"child"}, nil)
			assert.NoError(t, err)
		}()

		time.Sleep(time.Second)
		cancel()
		wg.Wait()

		assert.Contains(t, buffer.String(), "child ran")
		assert.NotContains(t, buffer.String(), "[svc] (running)  job running")
	})

	t.Run("Ready message printed again after service restarts", func(t *testing.T) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"service": {
					Command: []string{"sleep", "30"},
					Watch:   []string{"testdata/marker"},
					Type:    types.TaskTypeService,
				},
			},
		}

		wg := &sync.WaitGroup{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"service"}, nil)
			assert.NoError(t, err)
		}()

		sleep(t)

		// Trigger a restart by modifying the watched file
		err := os.WriteFile("testdata/marker", nil, 0644)
		assert.NoError(t, err)

		sleep(t)

		cancel()
		wg.Wait()

		// The ready message should appear twice: once initially, once after restart
		count := strings.Count(buffer.String(), "🔵 all requested tasks are running:")
		assert.Equal(t, 2, count)
	})

	// Without the UI (port 0), nothing reads the status channel. More status
	// changes than its capacity must not block the tasks.
	// A probe that fails stops the process. That is a failure of the task, and
	// not a cancel by a newer run or the shutdown, so the restart policy applies.
	runWithFailingProbe := func(t *testing.T, restartPolicy string, command string) (string, string, error) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()

		// nothing listens on the port, so the probe fails
		listener, err := net.Listen("tcp", "localhost:0")
		assert.NoError(t, err)
		port := listener.Addr().(*net.TCPAddr).Port
		assert.NoError(t, listener.Close())

		starts := filepath.Join(t.TempDir(), "starts")
		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"service": {
					Command:       []string{"sh", "-c", "echo start >> " + starts + "; " + command},
					Ports:         []types.Port{{}},
					RestartPolicy: restartPolicy,
					LivenessProbe: &types.Probe{TCPSocket: &types.TCPSocketAction{Port: uint16(port)}, PeriodSeconds: 1, FailureThreshold: 1},
				},
			},
		}

		done := make(chan error, 1)
		go func() {
			done <- RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"service"}, nil)
		}()
		read := func() string {
			data, _ := os.ReadFile(starts)
			return string(data)
		}
		var runErr error
		select {
		case runErr = <-done:
		case <-time.After(8 * time.Second):
			cancel()
			runErr = <-done
		}
		return read(), buffer.String(), runErr
	}

	t.Run("Service restarts after its liveness probe fails", func(t *testing.T) {
		starts, logs, _ := runWithFailingProbe(t, "", "exec sleep 30")
		assert.GreaterOrEqual(t, strings.Count(starts, "start"), 2, "the service must restart")
		assert.Contains(t, logs, "liveness probe failed")
	})

	// The probe also fails in the time between the exit and the restart.
	t.Run("Service with a liveness probe restarts after it exits", func(t *testing.T) {
		starts, _, _ := runWithFailingProbe(t, "", "exit 1")
		assert.GreaterOrEqual(t, strings.Count(starts, "start"), 2, "the service must restart")
	})

	t.Run("Failed liveness probe is a failure with restart policy Never", func(t *testing.T) {
		starts, _, err := runWithFailingProbe(t, "Never", "exec sleep 30")
		assert.Equal(t, 1, strings.Count(starts, "start"))
		assert.EqualError(t, err, "failed tasks: [service]")
	})

	// A run holds its lock while its hook runs, so the newer runs wait for it.
	// Each of them is replaced while it waits, but not the last one.
	t.Run("Only the last of the runs that wait for the lock starts", func(t *testing.T) {
		ctx, cancel, logger, buffer := setup(t)
		defer cancel()

		wf := &types.Workflow{
			Tasks: map[string]types.Task{
				"service": {Command: []string{"sh", "-c", "echo hello; sleep 30"}, Type: "Service", Watch: []string{"testdata/marker"},
					Lifecycle: &types.Lifecycle{OnExit: "hook"}},
				"hook": {Command: []string{"sleep", "2"}},
			},
		}

		done := make(chan error, 1)
		go func() {
			done <- RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"service"}, nil)
		}()
		sleep(t)
		// more than the time that the watcher waits for more changes
		for i := 0; i < 3; i++ {
			assert.NoError(t, os.WriteFile("testdata/marker", nil, 0644))
			time.Sleep(400 * time.Millisecond)
		}
		time.Sleep(2 * time.Second)
		cancel()
		assert.NoError(t, <-done)
		assert.Equal(t, 3, strings.Count(buffer.String(), "changed, re-running"))
		assert.Equal(t, 2, strings.Count(buffer.String(), "hello"))
	})

	t.Run("Many status changes without UI do not block", func(t *testing.T) {
		_, _, logger, _ := setup(t)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		tasks := map[string]types.Task{}
		var names []string
		for i := 0; i < 60; i++ {
			name := fmt.Sprintf("job%d", i)
			tasks[name] = types.Task{Command: []string{"true"}}
			names = append(names, name)
		}
		err := RunSubgraph(ctx, cancel, 0, false, logger, &types.Workflow{Tasks: tasks}, names, nil)
		assert.NoError(t, err)
		assert.NotErrorIs(t, ctx.Err(), context.DeadlineExceeded, "the tasks blocked")
	})

	// The status change of the last requested task makes kit exit. That must
	// not kill the hook of that task.
	hookWorkflow := func(t *testing.T, command string) (*types.Workflow, string) {
		marker := t.TempDir() + "/hook-ran"
		hook := "sleep 0.5 && touch " + marker
		return &types.Workflow{
			Tasks: map[string]types.Task{
				"job": {
					Command:       []string{"sh", "-c", command},
					RestartPolicy: "Never",
					Lifecycle:     &types.Lifecycle{OnSuccess: "on-success", OnFailure: "on-failure"},
				},
				"on-success": {Sh: hook},
				"on-failure": {Sh: hook},
			},
		}, marker
	}

	t.Run("onSuccess hook of the last task completes", func(t *testing.T) {
		ctx, cancel, logger, _ := setup(t)
		defer cancel()
		wf, marker := hookWorkflow(t, "true")
		err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"job"}, nil)
		assert.NoError(t, err)
		assert.FileExists(t, marker)
	})

	t.Run("onFailure hook of a failed task completes", func(t *testing.T) {
		ctx, cancel, logger, _ := setup(t)
		defer cancel()
		wf, marker := hookWorkflow(t, "false")
		err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"job"}, nil)
		assert.EqualError(t, err, "failed tasks: [job]")
		assert.FileExists(t, marker)
	})

	t.Run("Graph hooks", func(t *testing.T) {
		for _, tc := range []struct {
			command, want string
		}{{"true", "graph-success"}, {"false", "graph-failure"}} {
			t.Run(tc.want, func(t *testing.T) {
				ctx, cancel, logger, _ := setup(t)
				defer cancel()
				dir := t.TempDir()
				wf := &types.Workflow{
					Lifecycle: &types.Lifecycle{OnSuccess: "graph-success", OnFailure: "graph-failure"},
					Tasks: map[string]types.Task{
						"job":           {Command: []string{tc.command}, RestartPolicy: "Never"},
						"graph-success": {Sh: "touch " + dir + "/graph-success"},
						"graph-failure": {Sh: "touch " + dir + "/graph-failure"},
					},
				}
				_ = RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"job"}, nil)
				entries, err := os.ReadDir(dir)
				assert.NoError(t, err)
				if assert.Len(t, entries, 1, "exactly one graph hook runs") {
					assert.Equal(t, tc.want, entries[0].Name())
				}
			})
		}
	})

	// onExit runs after every run, whatever the result, and after onSuccess
	// or onFailure. It gets KIT_TASK, KIT_PHASE and KIT_EXIT_CODE.
	t.Run("onExit hook", func(t *testing.T) {
		record := func(file, name string) types.Task {
			return types.Task{Sh: `echo "` + name + ` $KIT_TASK $KIT_PHASE $KIT_EXIT_CODE" >> ` + file}
		}
		for _, tc := range []struct {
			name, command string
			wantErr       bool
			want          string
		}{
			{"succeeded", "true", false, "on-success job succeeded 0\non-exit job succeeded 0\ngraph-exit  succeeded \n"},
			{"failed", "exit 3", true, "on-failure job failed 3\non-exit job failed 3\ngraph-exit  failed \n"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				ctx, cancel, logger, _ := setup(t)
				defer cancel()
				file := t.TempDir() + "/hooks"
				wf := &types.Workflow{
					Lifecycle: &types.Lifecycle{OnExit: "graph-exit"},
					Tasks: map[string]types.Task{
						"job": {
							Sh:            tc.command,
							RestartPolicy: "Never",
							Lifecycle:     &types.Lifecycle{OnSuccess: "on-success", OnFailure: "on-failure", OnExit: "on-exit"},
						},
						"on-success": record(file, "on-success"),
						"on-failure": record(file, "on-failure"),
						"on-exit":    record(file, "on-exit"),
						"graph-exit": record(file, "graph-exit"),
					},
				}
				err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"job"}, nil)
				assert.Equal(t, tc.wantErr, err != nil)
				data, err := os.ReadFile(file)
				assert.NoError(t, err)
				assert.Equal(t, tc.want, string(data))
			})
		}

		// Ctrl-C cancels the root context. The run is cancelled, so no
		// onSuccess or onFailure runs, but onExit does, and so does the
		// onExit of the workflow.
		t.Run("cancelled", func(t *testing.T) {
			ctx, cancel, logger, _ := setup(t)
			defer cancel()
			file := t.TempDir() + "/hooks"
			wf := &types.Workflow{
				Lifecycle: &types.Lifecycle{OnSuccess: "graph-success", OnFailure: "graph-failure", OnExit: "graph-exit"},
				Tasks: map[string]types.Task{
					"service": {
						Command:   []string{"sleep", "30"},
						Lifecycle: &types.Lifecycle{OnSuccess: "on-success", OnFailure: "on-failure", OnExit: "on-exit"},
					},
					"on-success":    record(file, "on-success"),
					"on-failure":    record(file, "on-failure"),
					"on-exit":       record(file, "on-exit"),
					"graph-success": record(file, "graph-success"),
					"graph-failure": record(file, "graph-failure"),
					"graph-exit":    record(file, "graph-exit"),
				},
			}
			go func() {
				time.Sleep(500 * time.Millisecond)
				cancel()
			}()
			err := RunSubgraph(ctx, cancel, 0, false, logger, wf, []string{"service"}, nil)
			assert.NoError(t, err)
			data, err := os.ReadFile(file)
			assert.NoError(t, err)
			assert.Equal(t, "on-exit service cancelled \ngraph-exit  cancelled \n", string(data))
		})
	})
}

func sleep(t *testing.T) {
	x := 200 * time.Millisecond
	t.Logf("sleeping for %s", x)
	time.Sleep(x)
}
