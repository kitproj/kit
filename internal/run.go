package internal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/kitproj/kit/internal/proc"
	"github.com/kitproj/kit/internal/types"
	"github.com/kitproj/kit/internal/util"
	"github.com/kitproj/kit/internal/verified/completion"
	"github.com/kitproj/kit/internal/verified/dispatch"
	"github.com/kitproj/kit/internal/verified/hook"
	"github.com/kitproj/kit/internal/verified/runlock"
	"github.com/kitproj/kit/internal/verified/shutdown"
	"github.com/pkg/browser"
	"k8s.io/utils/strings/slices"
)

var poisonPill = struct{}{}

func RunSubgraph(ctx context.Context, cancel context.CancelFunc, port int, openBrowser bool, logger *log.Logger, wf *types.Workflow, taskNames []string, tasksToSkip []string) error {

	// check that the task names are valid
	for _, name := range taskNames {
		if _, ok := wf.Tasks[name]; !ok {
			return fmt.Errorf("task %q not found in workflow", name)
		}
	}

	// validate all tasks
	for name, task := range wf.Tasks {
		if err := task.Validate(); err != nil {
			return fmt.Errorf("task %q is invalid: %w", name, err)
		}
	}

	// check skipped tasks are valid
	for _, name := range tasksToSkip {
		if _, ok := wf.Tasks[name]; !ok {
			return fmt.Errorf("skipped task %q not found in workflow", name)
		}
	}

	// name is last part of pwd
	pwd := os.Getenv("PWD")
	name := filepath.Base(pwd)

	dag := NewDAG[bool](name)
	for name, t := range wf.Tasks {
		dag.AddNode(name, true)
		for _, dependency := range t.Dependencies {
			if _, ok := wf.Tasks[dependency]; !ok {
				return fmt.Errorf("task %q depends on unknown task %q", name, dependency)
			}
			dag.AddEdge(dependency, name)
		}
	}
	if cycle := dag.findCycle(); cycle != nil {
		return fmt.Errorf("dependency cycle detected: %s", strings.Join(cycle, " -> "))
	}
	visited := dag.Subgraph(taskNames)

	taskByName := wf.Tasks
	subgraph := NewDAG[*TaskNode](name)
	for name := range visited {
		task := taskByName[name]

		logFile := filepath.Join("logs", fmt.Sprintf("%s.log", name))
		if task.Log != "" {
			logFile = task.Log
		}

		subgraph.AddNode(name, &TaskNode{
			Name:    name,
			logFile: logFile,
			Task:    task,
			Status:  dispatch.Status{Phase: "pending"},
			cancel:  func() {},
			mu:      &sync.Mutex{}})
		for _, parent := range dag.Parents[name] {
			subgraph.AddEdge(parent, name)
		}
	}

	events := make(chan any, len(subgraph.Nodes)*2)

	// schedule the tasks in the subgraph that are ready to run , this is done by sending the task name to the events channel of any task that does not have any parents
	for taskName := range subgraph.Nodes {
		if len(subgraph.Parents[taskName]) == 0 {
			events <- taskName
		}
	}

	if len(subgraph.Nodes) == 0 {
		logger.Println("no tasks to run")
		return nil
	}

	setTerminalTitle(workflowTitle(name, subgraph.Nodes))

	// create logs directory
	if err := os.MkdirAll("logs", 0755); err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("failed to create logs directory: %w", err)
	}

	// start a file watcher for each task
	for _, node := range subgraph.Nodes {

		// start watching files for changes
		watcher, err := fsnotify.NewWatcher()
		if err != nil {
			return fmt.Errorf("failed to create watcher: %w", err)
		}
		for _, source := range node.Task.Watch {
			watchPath := filepath.Join(node.Task.WorkingDir, source)
			info, err := os.Stat(watchPath)
			if err != nil {
				return fmt.Errorf("failed to stat %q: %w", source, err)
			}
			if info.IsDir() {
				// Walk the directory tree to add the directory and all subdirectories
				err := filepath.Walk(watchPath, func(path string, info os.FileInfo, err error) error {
					if err != nil {
						return err
					}
					if info.IsDir() {
						if err := watcher.Add(path); err != nil {
							return fmt.Errorf("failed to watch %q: %w", path, err)
						}
					}
					return nil
				})
				if err != nil {
					return fmt.Errorf("failed to walk %q: %w", source, err)
				}
			} else {
				// It's a file, watch it directly
				if err := watcher.Add(watchPath); err != nil {
					return fmt.Errorf("failed to watch %q: %w", source, err)
				}
			}
		}
		defer watcher.Close()

		go func() {
			debounceTimer := time.AfterFunc(0, func() {})
			defer debounceTimer.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case event := <-watcher.Events:
					// Handle file writes
					if event.Op&fsnotify.Write == fsnotify.Write {
						debounceTimer.Stop()
						debounceTimer = time.AfterFunc(100*time.Millisecond, func() {
							logger.Printf("[%s] %s changed, re-running\n", node.Name, event.Name)
							events <- node.Name
						})
					}
					// Handle new directories being created - add them to the watcher
					if event.Op&fsnotify.Create == fsnotify.Create {
						if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
							_ = watcher.Add(event.Name)
						}
						debounceTimer.Stop()
						debounceTimer = time.AfterFunc(100*time.Millisecond, func() {
							logger.Printf("[%s] %s created, re-running\n", node.Name, event.Name)
							events <- node.Name
						})
					}
				}
			}
		}()
	}

	semaphores := util.NewSemaphores(wf.Semaphores)

	wg := &sync.WaitGroup{}

	statusEvents := make(chan *TaskNode, 100)
	// Only the UI reads statusEvents. Without the UI, a send blocks for ever
	// when the channel is full, so do not send.
	sendStatus := func(node *TaskNode) {
		if port > 0 {
			statusEvents <- node
		}
	}

	if port > 0 {
		go StartServer(ctx, port, wg, subgraph, statusEvents)
		if openBrowser {
			if err := browser.OpenURL(fmt.Sprintf("http://localhost:%d", port)); err != nil {
				return fmt.Errorf("failed to open browser: %v", err)
			}
		}
	}

	stallTimers := map[string]*time.Timer{}
	for name, taskNode := range subgraph.Nodes {
		stalledTime := taskNode.Task.GetStalledTimeout()
		stallTimers[name] = time.AfterFunc(stalledTime, func() {
			if message, ok := taskNode.markStalled(stalledTime); ok {
				logger.Printf("[%s] %s\n", taskNode.Name, message)
				sendStatus(taskNode)
			}
		})
	}

	allRunning := false
	graphCompleted := false

	// Parent generations at the last dispatch of each task, in DAG order.
	lastRuns := map[string][]int{}

	for {
		select {
		case <-ctx.Done():

			logger.Println("waiting for all tasks to complete")

			// keep draining events so task/watcher goroutines blocked on a full
			// channel can reach wg.Done() instead of deadlocking shutdown
			shutdown.Wait(wg, events, statusEvents)

			// if any task failed, we will return an error
			var failures []string
			for _, node := range subgraph.Nodes {

				color := 30
				faint := 0
				phase := node.getPhase()
				switch phase {
				case "failed":
					// red
					color = 31
					faint = 1
					failures = append(failures, node.Name)
				case "pending", "waiting":
					faint = 2
				}

				logger.Printf("\033[%d;%dm[%s] (%s) %s\033[0m\n", faint, color, node.Name, phase, node.getMessage())
			}

			// all task goroutines (and so all task hooks) are done
			graphEnv := hookEnv("", hook.GraphPhase(len(failures) > 0, graphCompleted), nil)
			runLifecycleHook(hook.ForGraph(len(failures) > 0, graphCompleted, wf.Lifecycle.GetOnSuccess(), wf.Lifecycle.GetOnFailure()), graphEnv, wf, os.Stdout, logger)
			// onExit runs last, whatever the result, also after an interrupt
			runLifecycleHook(wf.Lifecycle.GetOnExit(), graphEnv, wf, os.Stdout, logger)

			if len(failures) > 0 {
				setTerminalTitle(workflowTitle(name, subgraph.Nodes))
				ringTerminalBell()
				return fmt.Errorf("failed tasks: %v", failures)
			}
			return nil
		case event := <-events:
			switch x := event.(type) {
			// if we get the poison pill, we should see if any job tasks are failed, if so we must exist
			// if all jobs are either succeeded or skipped, we can exit
			case struct{}:
				tasks := make(map[string]completion.Task, len(subgraph.Nodes))
				for _, node := range subgraph.Nodes {
					task := completion.Task{
						Phase:   node.getPhase(),
						IsJob:   node.Task.GetType() != types.TaskTypeService,
						Restart: node.Task.GetRestartPolicy(),
					}
					tasks[node.Name] = task
					// Check if task should cause immediate exit
					if completion.Fatal(task) {
						logger.Printf("🚫 exiting because task %q failed and should not be restarted", node.Name)
						cancel()
					}
				}
				requested := make([]completion.Task, 0, len(taskNames))
				for _, x := range taskNames {
					requested = append(requested, tasks[x])
				}

				if completion.Finished(requested) {
					logger.Println("✅ exiting because all requested tasks completed and none should be restarted")
					graphCompleted = true
					setTerminalTitle(workflowTitle(name, subgraph.Nodes))
					ringTerminalBell()
					cancel()
				} else if completion.AllComplete(requested) {
					if !allRunning {
						allRunning = true
						logger.Println("🔵 all requested tasks are running:")
						// print a list of running tasks, and their ports
						for _, node := range subgraph.Nodes {
							if p := node.getPhase(); (p == "running" || p == "stalled") && node.Task.Ports != nil {
								for _, port := range node.Task.Ports {
									logger.Printf(" - %s: http://localhost:%d\n", node.Name, port.GetHostPort())
								}
							}
						}
						setTerminalTitle(workflowTitle(name, subgraph.Nodes))
						ringTerminalBell()
					}
				} else {
					allRunning = false
				}

			// the event is the name of the task to run
			case string, childEvent:
				// Kit exits now. A new run would not start, and it must not hide
				// the result of the last one.
				if ctx.Err() != nil {
					continue
				}

				var taskName string
				child, fromParent := x.(childEvent)
				if fromParent {
					taskName = string(child)
				} else {
					taskName = x.(string)
				}

				// we will only execute this task, if its parents are "succeeded" or "skipped" or ("running" and the task is a service)
				parentNames := subgraph.Parents[taskName]
				parents := make([]dispatch.Parent, len(parentNames))
				parentGens := make([]int, len(parentNames))
				for i, parentName := range parentNames {
					node := subgraph.Nodes[parentName]
					parent := node.asParent()
					parents[i] = parent
					parentGens[i] = parent.Generation
					if dispatch.Blocked(parent.Phase, parent.IsJob) {
						logger.Printf("task %q is blocked by %q (%s): %s\n", taskName, parentName, parent.Phase, node.getMessage())
					}
				}

				last, dispatched := lastRuns[taskName]
				if !dispatch.Start(parents, last, dispatched, fromParent) {
					continue
				}
				lastRuns[taskName] = parentGens

				// we might already be pending, waiting, starting or running this task, so we don't want to start it again
				node := subgraph.Nodes[taskName]

				node.doCancel()
				allRunning = false

				// Make and store the cancel of the new run before the goroutine
				// starts. If the goroutine stored it, a second event could come
				// first and doCancel would not stop this run.
				runCtx, runCancel := context.WithCancel(ctx)
				node.setCancel(runCancel)
				// The result of the run before does not count any more, also if the
				// new run must wait for it to end.
				run := node.Status.Begin()

				// each task is executed in a separate goroutine
				wg.Add(1)

				go func(node *TaskNode, ctx context.Context, cancel context.CancelFunc) {

					defer cancel()

					// send a poison pill to indicate that we've finish and the main loop must check to see if we need to exit
					defer func() { events <- poisonPill }()
					defer wg.Done()

					// lock the task, so we do not run two instances of it at the same time
					if started := runlock.Enter(ctx, node.mu); !started {
						return
					}
					defer node.mu.Unlock()

					t := node.Task

					var out io.Writer = &logWriter{
						logger: logger,
						prefixSuffixProvider: func() (string, string) {
							return fmt.Sprintf("%s[%s] (%s)  ", color(node.Name), node.Name, node.getPhase()), "\033[0m"
						},
					}

					logger := log.New(out, "", 0)

					updateNodeStatus := func(node *TaskNode, phase, message string, releasesChildren bool) {
						if !node.Status.Update(run, phase, message, releasesChildren) {
							// a newer run replaced this one
							return
						}
						stallTimers[node.Name].Reset(node.Task.GetStalledTimeout())
						setTerminalTitle(workflowTitle(name, subgraph.Nodes))
						logger.Println(message)
						sendStatus(node)
						events <- poisonPill
					}
					setNodeStatus := func(node *TaskNode, phase, message string) {
						updateNodeStatus(node, phase, message, false)
					}

					setNodeStatus(node, "waiting", "")

					queueChildren := func() {
						for _, child := range subgraph.Children[node.Name] {
							// only queue tasks in the subgraph
							if _, ok := subgraph.Nodes[child]; ok {
								logger.Printf("queuing %q\n", child)
								events <- childEvent(child)
							}
						}
					}

					// if the task can be skipped, lets exit early
					if slices.Contains(tasksToSkip, node.Name) {
						updateNodeStatus(node, "skipped", "", true)
						queueChildren()
						return
					}
					if ok, reason := upToDate(ctx, t, types.Spec(*wf), out, logger); ok {
						updateNodeStatus(node, "skipped", reason, true)
						queueChildren()
						return
					}
					// a newer run or the shutdown cancelled this run while the status script ran
					if ctx.Err() != nil {
						return
					}

					// if the task needs a mutex, lets wait for it
					if t.Mutex != "" {
						mu := util.GetMutex(t.Mutex)
						setNodeStatus(node, "waiting", "waiting for mutex")
						mu.Lock()
						setNodeStatus(node, "waiting", "acquired mutex")
						defer mu.Unlock()
					}

					// if the task needs a semaphore, lets wait for it
					if t.Semaphore != "" {
						sema := semaphores.Get(t.Semaphore)
						setNodeStatus(node, "waiting", "waiting for semaphore")
						if err := sema.Acquire(ctx, 1); err != nil {
							// Acquire fails only if a newer run or the shutdown cancelled
							// this run while it waited, so the task did not fail
							setNodeStatus(node, "cancelled", "")
							return
						}
						setNodeStatus(node, "waiting", "acquired semaphore")
						defer sema.Release(1)
					}

					p := proc.New(taskName, t, logger, types.Spec(*wf))

					// A failed probe stops the process, but it does not cancel the
					// run: ctx means that a newer run or the shutdown replaced this
					// one, and then there is no restart.
					procCtx, stopProc := context.WithCancelCause(ctx)
					defer stopProc(nil)

					if probe := t.GetLivenessProbe(); probe != nil {
						liveFunc := func(live bool, err error) {
							if !live {
								stopProc(fmt.Errorf("liveness probe failed: %w", err))
							}
						}
						go probeLoop(procCtx, *probe, liveFunc)
					}
					if probe := t.GetReadinessProbe(); probe != nil {
						readyFunc := func(ready bool, err error) {
							if ready {
								updateNodeStatus(node, "running", "readiness probe succeeded", true)
								queueChildren()
							} else {
								stopProc(fmt.Errorf("readiness probe failed: %w", err))
							}
						}
						go probeLoop(procCtx, *probe, readyFunc)
					}

					if t.GetType() == types.TaskTypeService {
						if t.Ports != nil {
							setNodeStatus(node, "starting", "service starting")
						} else {
							updateNodeStatus(node, "running", "no ports to expose", true)
							queueChildren()
						}
					} else {
						// non a service, must be a job
						setNodeStatus(node, "running", "job running")
					}

					restart := func() {
						select {
						case <-ctx.Done():
						case <-time.After(3 * time.Second):
							logger.Println("restarting")
							cancel()
							events <- node.Name
						}
					}

					file, err := os.Create(node.logFile)
					if err != nil {
						setNodeStatus(node, "failed", fmt.Sprintf("failed to create log file: %v", err))
						return
					}
					defer file.Close()

					// if the task has a log file, we will write to that file, we sync after each write
					// so when we tail the log file, we see the output immediately
					buf := funcWriter(func(p []byte) (int, error) {
						stallTimers[node.Name].Reset(node.Task.GetStalledTimeout())
						if _, ok := node.unstall(); ok {
							stallTimers[node.Name].Reset(node.Task.GetStalledTimeout())
							setTerminalTitle(workflowTitle(name, subgraph.Nodes))
							logger.Println("output received")
							sendStatus(node)
							events <- poisonPill
						}
						n, err := file.Write(p)
						if err != nil {
							return n, err
						}
						if err := file.Sync(); err != nil {
							return n, err
						}
						return n, nil
					})

					if t.Log != "" {
						out = buf
					} else {
						out = io.MultiWriter(out, buf)
					}

					err = p.Run(procCtx, out, out)
					// the process ended because a probe failed: that is why the task failed
					if cause := context.Cause(procCtx); cause != nil && ctx.Err() == nil {
						err = cause
					}
					// the probes must not run while the task waits for its restart
					stopProc(nil)
					// if the task was cancelled, we don't want to restart it, this is normal exit
					if errors.Is(ctx.Err(), context.Canceled) {
						setNodeStatus(node, "cancelled", "")
						// clean up after a cancelled run too (Ctrl-C, kit exits, or a restart);
						// node.mu is still locked, so the next run starts after the clean-up
						runLifecycleHook(t.GetOnExit(), hookEnv(taskName, "cancelled", nil), wf, out, logger)
						return
					}

					env := hookEnv(taskName, "succeeded", err)
					if err != nil {
						setNodeStatus(node, "failed", fmt.Sprint(err))
						env = hookEnv(taskName, "failed", err)
					} else {
						updateNodeStatus(node, "succeeded", "", true)
					}
					// setNodeStatus sent a poison pill, so the main loop can cancel ctx
					// now (the last requested task is done, or a task failed). The hook
					// does not use ctx, so that this does not kill it.
					runLifecycleHook(hook.ForTask(err != nil, t.GetOnSuccess(), t.GetOnFailure()), env, wf, out, logger)
					runLifecycleHook(t.GetOnExit(), env, wf, out, logger)

					if err != nil {
						if t.GetRestartPolicy() != "Never" {
							restart()
						}
						return
					}

					if t.GetRestartPolicy() == "Always" {
						restart()
					}
					queueChildren()

				}(node, runCtx, runCancel)
			default:
				panic(fmt.Sprintf("unexpected event: %v", event))
			}
		}
	}
}

// runLifecycleHook runs the named task as a lifecycle hook, logging any errors.
// It is a best-effort operation: if the hook task fails, the error is logged
// but does not affect the triggering task's outcome.
//
// The hook does not use the context of the run or of kit: kit cancels these
// when it exits, and that must not kill a hook. Only a signal stops a hook.
//
// env is added to the env of the hook task (see hookEnv).
func runLifecycleHook(taskName string, env types.EnvVars, wf *types.Workflow, out io.Writer, logger *log.Logger) {
	if taskName == "" {
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	t, ok := wf.Tasks[taskName]
	if !ok {
		logger.Printf("lifecycle hook: task %q not found", taskName)
		return
	}
	// copy the env, so that we do not change the task in the workflow
	taskEnv := types.EnvVars{}
	for k, v := range t.Env {
		taskEnv[k] = v
	}
	for k, v := range env {
		taskEnv[k] = v
	}
	t.Env = taskEnv
	p := proc.New(taskName, t, logger, types.Spec(*wf))
	if err := p.Run(ctx, out, out); err != nil {
		logger.Printf("lifecycle hook failed: %v", err)
	}
}

// hookEnv returns the env that a lifecycle hook gets:
//
//   - KIT_TASK: the name of the task that ended, empty for a graph hook.
//   - KIT_PHASE: succeeded, failed or cancelled.
//   - KIT_EXIT_CODE: 0 if the run succeeded, the exit code of a host process
//     that failed, else empty (kit does not know it).
func hookEnv(taskName, phase string, err error) types.EnvVars {
	exitCode := ""
	var exitErr *exec.ExitError
	switch {
	case phase == "succeeded" && taskName != "":
		exitCode = "0"
	case errors.As(err, &exitErr):
		exitCode = strconv.Itoa(exitErr.ExitCode())
	}
	return types.EnvVars{"KIT_TASK": taskName, "KIT_PHASE": phase, "KIT_EXIT_CODE": exitCode}
}
