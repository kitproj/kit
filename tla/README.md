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
expected one: `Fixed` must find no error, and each bug config must still find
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

## Next steps

- Add a service with a readiness probe. `probeLoop` calls `setNodeStatus`
  and `queueChildren` outside `node.mu`, and it can call them after a new
  run has the lock.
- Add `mutex` and `semaphore`, and a watcher that sends a task name again.
- Add `Terminates` (`<>(mainPc = "done")`) under `FairSpec`.
