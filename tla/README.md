# TLA+ model of the Kit scheduler

`KitScheduler.tla` is a model of the scheduler in `internal/run.go`. The
model checker TLC examines all the interleavings of the goroutines. Go tests
and `-race` do not do this: they see only the interleavings that occur when
the tests run.

## What the model has

- The main event loop in `RunSubgraph`, which receives task names and poison
  pills.
- One goroutine for each dispatched run, with `node.mu`, `node.setCancel` and
  each `setNodeStatus` step (set the phase, send on `statusEvents`, send a
  poison pill).
- The stall timer of each task (`time.AfterFunc`), which reads the phase and
  then sets `stalled`.
- The bounded channels `events` (capacity `2 * len(nodes)`) and
  `statusEvents` (`StatusCap`, which is 100 in the code). The web UI reads
  `statusEvents` only when `UI = TRUE`.
- A diamond workflow: jobs `A` and `B`, and job `C`, which depends on both.
  `kit C` requests `C`.

The model has no time. Any timer can fire and any process can exit at any
moment. The model does not have services, probes, mutexes, semaphores, file
watchers or restarts yet. See "Next steps".

## Properties

| Name | Kind | Meaning |
|---|---|---|
| `NoConcurrentRun` | invariant | Two runs of a task never run at the same time (`node.mu`). |
| `NoDoubleRun` | invariant | No job succeeds twice. This workflow has no restarts and no watchers. |
| `NoOverflow` | invariant | `MaxG` goroutine ids are sufficient, so the result is complete. |
| deadlock | TLC check | `kit` never stops in a state from which it cannot exit. |

## Configs

| Config | Purpose |
|---|---|
| `DoubleRun.cfg` | The code as it is, without the stall timer. |
| `StallHang.cfg` | The code as it is, with the stall timer. |
| `NoUIHang.cfg` | `-p 0` (no UI), with `StatusCap` 4 to make the search short. |
| `Fixed.cfg` | The two fixes on (`FixStall`, `FixDedupe`) and the UI reading. |

## Run it

TLC needs Java 11 or later. `run.sh` runs it in a container, so you do not
have to install Java. Colima shares only the home directory with containers,
so keep the jar there:

```sh
mkdir -p ~/.cache/tla-tools
curl -sSfLo ~/.cache/tla-tools/tla2tools.jar \
  https://github.com/tlaplus/tlaplus/releases/download/v1.8.0/tla2tools.jar
tla/run.sh            # all configs
tla/run.sh DoubleRun  # one config
```

`tla/check.sh` runs all the configs and compares each result with the
expected one: `Fixed`, `HooksFixed` and `PipeFixed` must find no error, and each bug config must still find
its bug. The `TLA+` GitHub workflow runs it when `tla/` changes. If
`TLA2TOOLS` names the jar and `java` is on the PATH, the scripts run TLC
directly, not in a container.

The configs set `StatusCap` to 3 when the UI reads `statusEvents`. A larger
capacity gives the same behaviours but many more states.

## Results (TLC 1.8.0, 2026-12-07)

| Config | Result | Distinct states | Time |
|---|---|---|---|
| `DoubleRun` | `NoDoubleRun` violated | 352,385 | 5 s |
| `StallHang` | deadlock | 11,422,502 | 2 min 25 s |
| `NoUIHang` | deadlock | 2,141 | < 1 s |
| `Fixed` | no error, complete search | 5,174,712 | 1 min 11 s |

### 1. A job can run twice (`DoubleRun`)

A and B succeed, and each sends `C` to `events`. The main loop starts
goroutine G3 for the first `C`. Then it receives the second `C` before G3
calls `node.setCancel`, so `node.doCancel()` calls the old no-op cancel
(`cancelled` is empty in the trace), and the loop starts G4. G3 runs `C`
to success, then G4 gets `node.mu` and runs `C` again: `wins[C] = 2`.

It is not sufficient to call `setCancel` in the main loop before the `go`
statement, because G3 can finish before the second event comes. The loop
must drop an event for a task when no parent succeeded again since the
last dispatch of that task (`FixDedupe`). Events from watchers and restarts
must skip this check.

### 2. kit hangs after a stall (`StallHang`)

The stall timer of B reads `running`. B sets `succeeded` and sends `C`.
Then the timer sets `stalled`. The main loop receives `C`, finds B blocked
(`blocked()` is true for a stalled job) and drops the event. Then all
goroutines are done, `events` is empty and `kit` does not exit. The last
state:

```
phase = [A |-> "succeeded", B |-> "stalled", C |-> "pending"]
events = <<>>, pc = <<"done", "done", "unused", "unused">>
```

This occurs when a job writes no output for the stall timeout (30 s by
default) and exits at that moment. The fix is to read and write the phase
in one step under `node.status`, for example a `compareAndSetPhase` method
(`FixStall`).

### 3. With `-p 0`, every task blocks (`NoUIHang`)

No goroutine reads `statusEvents` when there is no UI. When the channel is
full, `setNodeStatus` blocks while it holds `node.mu`. The last state has A
and B at `s2` (the send after `succeeded`) with `status = 4`, and C never
starts. The code has a capacity of 100 and each run makes approximately 3
status changes, so a session with watchers or restarts hangs after
approximately 33 runs. Possible fixes: do not send when there is no UI, or
send without blocking.

### 4. The fixes (`Fixed`)

With `FixStall` and `FixDedupe` on and the UI reading, TLC searched the
full state space and found no error. `NoConcurrentRun` (`node.mu` works)
holds in every config.

## The fixes in the Go code

| Bug | Fix | Test |
|---|---|---|
| A job can run twice | `queueChildren` sends a `childEvent`, and the main loop starts a run for it only if `dispatches.fresh` (in `internal/dispatch.go`) says that a parent succeeded again. The main loop also stores the cancel of a run before it starts the goroutine. | `Test_dispatches_fresh` |
| kit hangs after a stall | `TaskNode.markStalled` and `TaskNode.unstall` read and write the phase in one step. | `Test_taskNode_markStalled` |
| With `-p 0`, every task blocks | Status changes go to `statusEvents` only when the UI runs (`port > 0`). | `TestRunSubgraph/Many_status_changes_without_UI_do_not_block` |

The model has `FixDedupe` and `FixStall`. It does not have the earlier
store of the cancel: that change only makes a superseded run stop sooner.

## Lifecycle hooks (`KitHooks.tla`)

`KitHooks.tla` is a smaller model of the lifecycle hooks (`onSuccess`,
`onFailure` and `onExit` on a task and on the workflow). It has the same
diamond, but each job can succeed or fail, with `restartPolicy: Never`. A
run that kit cancels (for example, B when A failed, or a Ctrl-C) runs only
`onExit`. The person can press Ctrl-C up to `MaxSigs` times; each hook has
a new signal context, so only a later Ctrl-C stops it. It leaves out
`node.mu`, the stall timers and `statusEvents`, and starts each task at
most once (the `FixDedupe` behaviour).

| Name | Kind | Meaning |
|---|---|---|
| `HookNotKilled` | invariant | Only an interrupt (SIGINT) stops a task hook. The exit of kit does not. |
| `EveryExitRan` | invariant | Without an interrupt, each run that started, also a cancelled run, had its `onExit` run to the end. |
| `ExitAfterOutcomeHook` | invariant | The `onExit` of a run starts after its `onSuccess` or `onFailure` hook ended. |
| `CancelledRunCleanedUp` | invariant | The Ctrl-C that cancels a run does not stop the `onExit` of that run. Only a second Ctrl-C does. |
| `GraphExitLast` | invariant | The graph `onExit` runs at each exit, also after an interrupt, and after all task goroutines are done. |
| `HookMatchesOutcome` | invariant | A task hook is the one for the outcome of its run. |
| `ChildAfterParentHook` | invariant | A child starts only after the hook of the parent that queued it ended. |
| `GraphHookLast` | invariant | The graph hook runs after all task goroutines (and their hooks) are done. |
| `GraphHookCorrect` | invariant | At exit: `onFailure` ran if and only if a task failed; `onSuccess` ran only if the requested tasks succeeded, and always if there was no failure and no interrupt. |
| `EveryHookRan` | invariant | Without an interrupt, each run that ended had its hook run to the end. |
| deadlock | TLC check | `kit` never stops in a state from which it cannot exit. |

| Config | Purpose | Result |
|---|---|---|
| `HookKilled.cfg` | The hook uses the context of the run (the first version of the hooks). | `HookNotKilled` violated, 845 distinct states |
| `HookNoExitOnCancel.cfg` | A cancelled run returns before the hooks (`ExitOnCancel = FALSE`), as before `onExit`. | `EveryExitRan` violated, 1,168 distinct states |
| `HooksFixed.cfg` | The hook has its own signal context (`FixHookCtx`), a cancelled run runs `onExit`, and up to two interrupts. | no error, 207,958 distinct states, 1 s |

### 5. kit kills a task hook (`HookKilled`)

A fails. `setNodeStatus(node, "failed", ...)` sends a poison pill, and then
the goroutine starts the `onFailure` hook. The main loop receives the pill,
finds a failed task with `restartPolicy: Never` and cancels the root
context. The context of the hook is a child of it, so the hook is killed.
The same occurs when the last requested task succeeds: the main loop sets
`graphCompleted` and cancels, and the `onSuccess` hook of that task is
killed. Thus the hook of the task that ends a session almost never runs to
the end.

The fix: `runLifecycleHook` runs each hook with a new
`signal.NotifyContext`, as the graph hooks did, not with the context of the
run. The main loop still waits for the goroutine (`wg.Wait`), so kit exits
only after the hook. Tests: `TestRunSubgraph/onSuccess_hook_of_the_last_task_completes`
and `TestRunSubgraph/onFailure_hook_of_a_failed_task_completes`.

### 6. A child does not wait for the hooks of all its parents

TLC also found that C can start while the `onSuccess` hook of B still runs:
A ended its hook and queued C after B succeeded. Each task queues its
children only after its own hook, so `ChildAfterParentHook` says only that
the parent that queued the child ended its hook. A hook is for side effects
such as a notification, so this behaviour is permitted.

### 7. A cancelled run has no clean-up (`HookNoExitOnCancel`)

Before `onExit` (#68), a run that kit cancelled returned before the hooks.
A fails, so the main loop cancels the root context while B runs. B is
cancelled and gets no hook, so its resources are not cleaned up. A service
never succeeds or fails, so it never had a hook. The fix: a cancelled run
runs `onExit` (`ExitOnCancel`). `node.mu` is still locked, so a restart of
the task starts after the clean-up. Tests: `TestRunSubgraph/onExit_hook`.

### The hook choice in Lean

`hook.ForTask` and `hook.ForGraph` (`internal/verified/hook`) choose the
hook name. Lean proves their contracts (`lean/Verify/Proofs/Hook.lean`),
and `ForGraph` in the model is the same function. `Lifecycle.GetOnSuccess`,
`GetOnFailure` and `GetOnExit` have contracts for a nil `Lifecycle`.
`hook.GraphPhase` gives the graph hooks `KIT_PHASE`, with the same priority
as `ForGraph`.

## The output pipe of a process (`KitProcess.tla`)

`KitProcess.tla` is a model of one run of a host job (`internal/proc/host.go`),
for [issue #48](https://github.com/kitproj/kit/issues/48): `yarn install`
sometimes runs for ever in kit, but ends in 30 s in a terminal.

kit gives a process an `io.Writer` for its output, not a file. Thus `os/exec`
makes a pipe and a goroutine copies the output from it. `cmd.Wait` returns
only when the process exited and the copy read EOF. The pipe gives EOF only
when all the processes that hold its write end closed it. If the command
starts a child that does not exit (for example, a build server that a
`postinstall` script starts), the child holds the pipe, `Wait` does not
return, and the job stays `running` with its last line of output. `host.stop`
stops the process group only after `Run` returns, so kit does not stop the
child. In a terminal, the shell waits only for `yarn`, so it ends.

The model has the leader (`yarn`), a child that can run for ever and can
leave the process group (`setsid`), the pipe, the copy goroutine, `Wait`,
Ctrl+C and `host.stop`. The leader exits in the end; the child and the person
do not have to do anything.

| Name | Kind | Meaning |
|---|---|---|
| `NoLostOutput` | invariant | When `Wait` returns (no Ctrl+C), kit has all the output of the leader. |
| `JobEnds` | temporal | The job ends when its command ends. |
| `NoLeakInGroup` | temporal | In the end, no child of the job runs in its process group. |
| deadlock | TLC check | |

| Config | Purpose | Result |
|---|---|---|
| `PipeHang.cfg` | The code without `cmd.WaitDelay`. | `JobEnds` violated, 272 distinct states |
| `PipeFixed.cfg` | `cmd.WaitDelay` (`FixWaitDelay`). | no error, 386 distinct states, < 1 s |

### 7. A child of a job holds its output open (`PipeHang`)

The leader starts a child that stays in the pipe. The leader exits. The copy
goroutine reads the output of the child, but never EOF, so `Wait` does not
return. TLC shows a worse case too: if the child left the process group,
Ctrl+C does not end the job either, because `host.stop` signals only the
group.

The fix: `host.Run` sets `cmd.WaitDelay` to the termination grace period
(3 s by default). That long after the leader exits (or after Ctrl+C),
`os/exec` closes the pipe, `Wait` returns, and the deferred cancel of `Run`
stops the process group. If the leader exited with code 0, `Run` ignores
`exec.ErrWaitDelay`. The model has no time, so the timer fires only when no
output of the leader is in the pipe: this is the assumption that the grace
period is longer than the time to copy that output. Output that the child
writes after the delay is lost, as in a terminal that closed.

Tests: `TestHost_Run_childKeepsOutputOpen` (`JobEnds` and `NoLeakInGroup`)
and `TestHost_Run_allOutput` (`NoLostOutput`).

The model does not have the writer of kit: the copy goroutine is fair. A
write that blocks in kit (for example on a full channel) also blocks the
copy, and then the pipe, and then the process.

## Next steps

- Add a service with a readiness probe. `probeLoop` calls `setNodeStatus`
  and `queueChildren` outside `node.mu`, and it can call them after a new
  run has the lock.
- Add `mutex` and `semaphore`, and a watcher that sends a task name again.
- Add `Terminates` (`<>(mainPc = "done")`) under `FairSpec`.
