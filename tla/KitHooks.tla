------------------------------ MODULE KitHooks ------------------------------
(***************************************************************************)
(* A model of the lifecycle hooks in internal/run.go.                      *)
(*                                                                         *)
(* Each task has an onSuccess and an onFailure hook, and the workflow has  *)
(* a graph onSuccess and onFailure hook. The workflow is a diamond: A and  *)
(* B are jobs, C is a job that depends on A and B, and `kit C` requests C. *)
(* Each job can succeed or fail, and has `restartPolicy: Never`.           *)
(*                                                                         *)
(* A task goroutine sets the final phase of its run (this sends a poison   *)
(* pill), then runs the hook, then queues its children. The main loop      *)
(* cancels the root context when the requested task succeeded or a task    *)
(* failed. When all goroutines are done, it runs one graph hook.           *)
(*                                                                         *)
(* KitScheduler.tla has the details of the scheduler (node.mu, the stall   *)
(* timers, statusEvents). This model leaves them out and has only the      *)
(* parts that the hooks touch, so that TLC can search it quickly.          *)
(***************************************************************************)
EXTENDS Naturals, Sequences, FiniteSets

CONSTANTS
    Interrupt,   \* TRUE if the person can stop kit (SIGINT) at any time
    FixHookCtx   \* the task hook does not use the context of the run, so
                 \* only a signal stops it (runLifecycleHook)

Tasks     == {"A", "B", "C"}
Parents   == [t \in Tasks |-> IF t = "C" THEN {"A", "B"} ELSE {}]
Children(t) == {c \in Tasks : t \in Parents[c]}
Requested == {"C"}
EvCap     == 2 * Cardinality(Tasks)   \* make(chan any, len(nodes)*2)
PILL      == "pill"
Outcomes  == {"succeeded", "failed"}

VARIABLES
    phase,       \* node.Phase
    pc,          \* where the goroutine of each task is
    toSend,      \* children that queueChildren has still to send
    hookRan,     \* the outcome whose task hook ran to the end, or "none"
    killed,      \* tasks whose hook a cancelled context killed
    events,      \* the events channel
    mainPc,      \* where the main loop is
    ctxDone,     \* the root context is cancelled
    completed,   \* graphCompleted in run.go
    interrupted, \* the person stopped kit
    graphHook    \* the graph hook that kit runs at exit

vars == <<phase, pc, toSend, hookRan, killed, events, mainPc, ctxDone,
          completed, interrupted, graphHook>>

TypeOK ==
    /\ phase \in [Tasks -> {"pending", "running", "cancelled"} \cup Outcomes]
    /\ pc \in [Tasks -> {"unused", "run", "hook", "q", "fpill", "done"}]
    /\ hookRan \in [Tasks -> {"none"} \cup Outcomes]
    /\ killed \subseteq Tasks
    /\ Len(events) <= EvCap
    /\ mainPc \in {"loop", "drain", "ghook", "done"}
    /\ graphHook \in {"none", "onSuccess", "onFailure"}

-----------------------------------------------------------------------------
(* Helpers *)

SendEvent(e) == Len(events) < EvCap /\ events' = Append(events, e)

Failed == {t \in Tasks : phase[t] = "failed"}

\* hook.ForGraph, which Lean proves (lean/Verify/Proofs/Hook.lean).
ForGraph(failed, done) ==
    IF failed THEN "onFailure" ELSE IF done THEN "onSuccess" ELSE "none"

\* The context that the task hook runs with is cancelled.
HookCancelled == IF FixHookCtx THEN interrupted ELSE ctxDone

-----------------------------------------------------------------------------
Init ==
    /\ phase = [t \in Tasks |-> "pending"]
    /\ pc = [t \in Tasks |-> "unused"]
    /\ toSend = [t \in Tasks |-> {}]
    /\ hookRan = [t \in Tasks |-> "none"]
    /\ killed = {}
    \* the roots go in the channel in map order, which is random
    /\ events \in {<<"A", "B">>, <<"B", "A">>}
    /\ mainPc = "loop"
    /\ ctxDone = FALSE
    /\ completed = FALSE
    /\ interrupted = FALSE
    /\ graphHook = "none"

-----------------------------------------------------------------------------
(* The main loop *)

\* The poison pill: a failed task with restartPolicy Never cancels; if all
\* the requested tasks succeeded, graphCompleted is set and kit cancels.
RecvPill ==
    /\ mainPc = "loop"
    /\ events /= <<>> /\ Head(events) = PILL
    /\ events' = Tail(events)
    /\ LET done == \A r \in Requested : phase[r] = "succeeded"
       IN /\ completed' = (completed \/ done)
          /\ ctxDone' = (ctxDone \/ done \/ Failed /= {})
    /\ UNCHANGED <<phase, pc, toSend, hookRan, killed, mainPc, interrupted,
                   graphHook>>

\* A task name. The scheduler starts at most one run of a task here (see
\* FixDedupe in KitScheduler.tla), and only when no parent blocks it.
RecvTask ==
    /\ mainPc = "loop"
    /\ events /= <<>> /\ Head(events) /= PILL
    /\ events' = Tail(events)
    /\ LET t == Head(events) IN
       IF pc[t] = "unused" /\ \A p \in Parents[t] : phase[p] = "succeeded"
       THEN /\ pc' = [pc EXCEPT ![t] = "run"]
            /\ phase' = [phase EXCEPT ![t] = "running"]
       ELSE UNCHANGED <<pc, phase>>
    /\ UNCHANGED <<toSend, hookRan, killed, mainPc, ctxDone, completed,
                   interrupted, graphHook>>

\* SIGINT: signal.NotifyContext cancels the root context.
Interrupted ==
    /\ Interrupt /\ ~interrupted /\ mainPc \in {"loop", "drain"}
    /\ interrupted' = TRUE /\ ctxDone' = TRUE
    /\ UNCHANGED <<phase, pc, toSend, hookRan, killed, events, mainPc,
                   completed, graphHook>>

Shutdown ==
    /\ mainPc = "loop" /\ ctxDone
    /\ mainPc' = "drain"
    /\ UNCHANGED <<phase, pc, toSend, hookRan, killed, events, ctxDone,
                   completed, interrupted, graphHook>>

Drain ==
    /\ mainPc = "drain" /\ events /= <<>>
    /\ events' = Tail(events)
    /\ UNCHANGED <<phase, pc, toSend, hookRan, killed, mainPc, ctxDone,
                   completed, interrupted, graphHook>>

\* wg.Wait() returns; choose the graph hook.
Finish ==
    /\ mainPc = "drain"
    /\ \A t \in Tasks : pc[t] \in {"unused", "done"}
    /\ mainPc' = "ghook"
    /\ graphHook' = ForGraph(Failed /= {}, completed)
    /\ UNCHANGED <<phase, pc, toSend, hookRan, killed, events, ctxDone,
                   completed, interrupted>>

\* The graph hook runs with a new signal context, then kit returns.
GraphHookEnd ==
    /\ mainPc = "ghook"
    /\ mainPc' = "done"
    /\ UNCHANGED <<phase, pc, toSend, hookRan, killed, events, ctxDone,
                   completed, interrupted, graphHook>>

-----------------------------------------------------------------------------
(* The goroutine of a task run. The labels follow the code in order:      *)
(*   run    p.Run(ctx, ...), then setNodeStatus with the final phase       *)
(*   hook   runLifecycleHook(hook.ForTask(...))                            *)
(*   q      queueChildren()                                                *)
(*   fpill  the deferred poison pill                                       *)

Goto(t, l) == pc' = [pc EXCEPT ![t] = l]

Step(t) ==
    \* The process exits. A cancelled context kills it.
    \/ /\ pc[t] = "run" /\ ctxDone
       /\ phase' = [phase EXCEPT ![t] = "cancelled"]
       /\ SendEvent(PILL) /\ Goto(t, "fpill")
       /\ UNCHANGED <<toSend, hookRan, killed>>
    \/ /\ pc[t] = "run" /\ ~ctxDone
       /\ \E r \in Outcomes : phase' = [phase EXCEPT ![t] = r]
       /\ SendEvent(PILL) /\ Goto(t, "hook")
       /\ UNCHANGED <<toSend, hookRan, killed>>
    \* The hook ends. If its context was cancelled while it ran, it was killed.
    \/ /\ pc[t] = "hook"
       /\ IF HookCancelled
          THEN /\ killed' = killed \cup {t}
               /\ UNCHANGED hookRan
          ELSE /\ hookRan' = [hookRan EXCEPT ![t] = phase[t]]
               /\ UNCHANGED killed
       /\ IF phase[t] = "succeeded"
          THEN Goto(t, "q") /\ toSend' = [toSend EXCEPT ![t] = Children(t)]
          ELSE Goto(t, "fpill") /\ UNCHANGED toSend
       /\ UNCHANGED <<phase, events>>
    \/ /\ pc[t] = "q" /\ toSend[t] /= {}
       /\ \E c \in toSend[t] :
            /\ SendEvent(c)
            /\ toSend' = [toSend EXCEPT ![t] = @ \ {c}]
       /\ UNCHANGED <<phase, pc, hookRan, killed>>
    \/ /\ pc[t] = "q" /\ toSend[t] = {} /\ Goto(t, "fpill")
       /\ UNCHANGED <<phase, toSend, hookRan, killed, events>>
    \/ /\ pc[t] = "fpill" /\ SendEvent(PILL) /\ Goto(t, "done")
       /\ UNCHANGED <<phase, toSend, hookRan, killed>>

Goroutine(t) ==
    /\ Step(t)
    /\ UNCHANGED <<mainPc, ctxDone, completed, interrupted, graphHook>>

-----------------------------------------------------------------------------
\* kit exited. Stutter here, so that TLC does not call it a deadlock.
Exited == mainPc = "done" /\ UNCHANGED vars

Next ==
    \/ RecvPill \/ RecvTask \/ Interrupted \/ Shutdown \/ Drain \/ Finish
    \/ GraphHookEnd
    \/ \E t \in Tasks : Goroutine(t)
    \/ Exited

Spec == Init /\ [][Next]_vars

-----------------------------------------------------------------------------
(* Properties *)

\* Only the person can stop a hook. kit's own exit does not kill it.
HookNotKilled == ~interrupted => killed = {}

\* A task hook is the one for the outcome of its run.
HookMatchesOutcome ==
    \A t \in Tasks : hookRan[t] /= "none" => hookRan[t] = phase[t]

\* A task queues its children only after its hook ended, so a child starts
\* only after the hook of at least one parent ended. It does not wait for
\* all the parents' hooks: with two parents, C can start while the hook of
\* B still runs (A queued C). See tla/README.md.
ChildAfterParentHook ==
    \A c \in Tasks : (pc[c] /= "unused" /\ Parents[c] /= {}) =>
        \E p \in Parents[c] : pc[p] \in {"q", "fpill", "done"}

\* The graph hook runs after all the task goroutines, and so all the task
\* hooks, are done.
GraphHookLast ==
    mainPc \in {"ghook", "done"} => \A t \in Tasks : pc[t] \in {"unused", "done"}

\* When kit exits: if a task failed, onFailure ran; onSuccess ran only if
\* the requested tasks succeeded; and without an interrupt or a failure,
\* onSuccess ran.
GraphHookCorrect ==
    mainPc = "done" =>
        /\ (graphHook = "onFailure") = (Failed /= {})
        /\ graphHook = "onSuccess" =>
               \A r \in Requested : phase[r] = "succeeded"
        /\ (~interrupted /\ Failed = {}) => graphHook = "onSuccess"

\* Without an interrupt, each run that ended had its hook run to the end.
EveryHookRan ==
    (mainPc = "done" /\ ~interrupted) =>
        \A t \in Tasks : phase[t] \in Outcomes => hookRan[t] = phase[t]
=============================================================================
