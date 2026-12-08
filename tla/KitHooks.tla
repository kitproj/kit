------------------------------ MODULE KitHooks ------------------------------
(***************************************************************************)
(* A model of the lifecycle hooks in internal/run.go.                      *)
(*                                                                         *)
(* Each task has an onSuccess, an onFailure and an onExit hook, and the   *)
(* workflow has a graph onSuccess, onFailure and onExit hook. onExit runs  *)
(* after each run, also a cancelled one. The workflow is a diamond: A and  *)
(* B are jobs, C is a job that depends on A and B, and `kit C` requests C. *)
(* Each job can succeed or fail, and has `restartPolicy: Never`.           *)
(*                                                                         *)
(* A task goroutine sets the final phase of its run (this sends a poison   *)
(* pill), then runs the onSuccess or onFailure hook, then onExit, then     *)
(* queues its children. A cancelled run runs only onExit. The main loop    *)
(* cancels the root context when the requested task succeeded or a task    *)
(* failed. When all goroutines are done, it runs one graph hook, then the  *)
(* graph onExit.                                                           *)
(*                                                                         *)
(* A hook gets a new signal context when it starts, so only a signal that  *)
(* comes after the start stops it. The person can press Ctrl-C up to       *)
(* MaxSigs times.                                                          *)
(*                                                                         *)
(* KitScheduler.tla has the details of the scheduler (node.mu, the stall   *)
(* timers, statusEvents). This model leaves them out and has only the      *)
(* parts that the hooks touch, so that TLC can search it quickly.          *)
(***************************************************************************)
EXTENDS Naturals, Sequences, FiniteSets

CONSTANTS
    MaxSigs,     \* how many times the person can press Ctrl-C (SIGINT)
    FixHookCtx,  \* the task hook does not use the context of the run, so
                 \* only a signal stops it (runLifecycleHook)
    ExitOnCancel \* a cancelled run runs onExit (FALSE: the run returns
                 \* before the hooks, as the code did before onExit)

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
    exitRan,     \* tasks whose onExit hook ran to the end
    hookSig,     \* the value of sigs when the current hook of a task started
    events,      \* the events channel
    mainPc,      \* where the main loop is
    ctxDone,     \* the root context is cancelled
    completed,   \* graphCompleted in run.go
    sigs,        \* how many times the person pressed Ctrl-C
    graphHook,   \* the graph hook that kit runs at exit
    graphExit    \* the graph onExit hook ran

vars == <<phase, pc, toSend, hookRan, killed, exitRan, hookSig, events,
          mainPc, ctxDone, completed, sigs, graphHook, graphExit>>

interrupted == sigs > 0

TypeOK ==
    /\ phase \in [Tasks -> {"pending", "running", "cancelled"} \cup Outcomes]
    /\ pc \in [Tasks -> {"unused", "run", "hook", "xhook", "q", "fpill", "done"}]
    /\ hookRan \in [Tasks -> {"none"} \cup Outcomes]
    /\ killed \subseteq Tasks
    /\ exitRan \subseteq Tasks
    /\ hookSig \in [Tasks -> 0..MaxSigs]
    /\ sigs \in 0..MaxSigs
    /\ Len(events) <= EvCap
    /\ mainPc \in {"loop", "drain", "ghook", "gexit", "done"}
    /\ graphHook \in {"none", "onSuccess", "onFailure"}

-----------------------------------------------------------------------------
(* Helpers *)

SendEvent(e) == Len(events) < EvCap /\ events' = Append(events, e)

Failed == {t \in Tasks : phase[t] = "failed"}

\* hook.ForGraph, which Lean proves (lean/Verify/Proofs/Hook.lean).
ForGraph(failed, done) ==
    IF failed THEN "onFailure" ELSE IF done THEN "onSuccess" ELSE "none"

\* The context that the current hook of t runs with is cancelled. With the
\* fix, it is a new signal context, so only a later signal cancels it.
HookCancelled(t) == IF FixHookCtx THEN sigs > hookSig[t] ELSE ctxDone

-----------------------------------------------------------------------------
Init ==
    /\ phase = [t \in Tasks |-> "pending"]
    /\ pc = [t \in Tasks |-> "unused"]
    /\ toSend = [t \in Tasks |-> {}]
    /\ hookRan = [t \in Tasks |-> "none"]
    /\ killed = {}
    /\ exitRan = {}
    /\ hookSig = [t \in Tasks |-> 0]
    \* the roots go in the channel in map order, which is random
    /\ events \in {<<"A", "B">>, <<"B", "A">>}
    /\ mainPc = "loop"
    /\ ctxDone = FALSE
    /\ completed = FALSE
    /\ sigs = 0
    /\ graphHook = "none"
    /\ graphExit = FALSE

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
    /\ UNCHANGED <<phase, pc, toSend, hookRan, killed, mainPc, sigs,
                   graphHook, exitRan, hookSig, graphExit>>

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
                   sigs, graphHook, exitRan, hookSig, graphExit>>

\* SIGINT: signal.NotifyContext cancels the root context and the context
\* of each hook that runs.
Interrupted ==
    /\ sigs < MaxSigs /\ mainPc \in {"loop", "drain"}
    /\ sigs' = sigs + 1 /\ ctxDone' = TRUE
    /\ UNCHANGED <<phase, pc, toSend, hookRan, killed, events, mainPc,
                   completed, graphHook, exitRan, hookSig, graphExit>>

Shutdown ==
    /\ mainPc = "loop" /\ ctxDone
    /\ mainPc' = "drain"
    /\ UNCHANGED <<phase, pc, toSend, hookRan, killed, events, ctxDone,
                   completed, sigs, graphHook, exitRan, hookSig, graphExit>>

Drain ==
    /\ mainPc = "drain" /\ events /= <<>>
    /\ events' = Tail(events)
    /\ UNCHANGED <<phase, pc, toSend, hookRan, killed, mainPc, ctxDone,
                   completed, sigs, graphHook, exitRan, hookSig, graphExit>>

\* wg.Wait() returns; choose the graph hook.
Finish ==
    /\ mainPc = "drain"
    /\ \A t \in Tasks : pc[t] \in {"unused", "done"}
    /\ mainPc' = "ghook"
    /\ graphHook' = ForGraph(Failed /= {}, completed)
    /\ UNCHANGED <<phase, pc, toSend, hookRan, killed, events, ctxDone,
                   completed, sigs, exitRan, hookSig, graphExit>>

\* The graph hook runs with a new signal context.
GraphHookEnd ==
    /\ mainPc = "ghook"
    /\ mainPc' = "gexit"
    /\ UNCHANGED <<phase, pc, toSend, hookRan, killed, events, ctxDone,
                   completed, sigs, graphHook, exitRan, hookSig, graphExit>>

\* The graph onExit runs always, also after an interrupt, then kit returns.
GraphExitEnd ==
    /\ mainPc = "gexit"
    /\ mainPc' = "done" /\ graphExit' = TRUE
    /\ UNCHANGED <<phase, pc, toSend, hookRan, killed, events, ctxDone,
                   completed, sigs, graphHook, exitRan, hookSig>>

-----------------------------------------------------------------------------
(* The goroutine of a task run. The labels follow the code in order:      *)
(*   run    p.Run(ctx, ...), then setNodeStatus with the final phase       *)
(*   hook   runLifecycleHook(hook.ForTask(...))                            *)
(*   xhook  runLifecycleHook(t.GetOnExit())                                *)
(*   q      queueChildren()                                                *)
(*   fpill  the deferred poison pill                                       *)

Goto(t, l) == pc' = [pc EXCEPT ![t] = l]

\* A hook of t starts: runLifecycleHook makes a new signal context.
StartHook(t) == hookSig' = [hookSig EXCEPT ![t] = sigs]

Step(t) ==
    \* The process exits. A cancelled context kills it. A cancelled run
    \* runs only onExit.
    \/ /\ pc[t] = "run" /\ ctxDone
       /\ phase' = [phase EXCEPT ![t] = "cancelled"]
       /\ SendEvent(PILL)
       /\ IF ExitOnCancel
          THEN Goto(t, "xhook") /\ StartHook(t)
          ELSE Goto(t, "fpill") /\ UNCHANGED hookSig
       /\ UNCHANGED <<toSend, hookRan, killed, exitRan>>
    \/ /\ pc[t] = "run" /\ ~ctxDone
       /\ \E r \in Outcomes : phase' = [phase EXCEPT ![t] = r]
       /\ SendEvent(PILL) /\ Goto(t, "hook") /\ StartHook(t)
       /\ UNCHANGED <<toSend, hookRan, killed, exitRan>>
    \* The onSuccess or onFailure hook ends. If its context was cancelled
    \* while it ran, it was killed. Then onExit starts.
    \/ /\ pc[t] = "hook"
       /\ IF HookCancelled(t)
          THEN /\ killed' = killed \cup {t}
               /\ UNCHANGED hookRan
          ELSE /\ hookRan' = [hookRan EXCEPT ![t] = phase[t]]
               /\ UNCHANGED killed
       /\ Goto(t, "xhook") /\ StartHook(t)
       /\ UNCHANGED <<phase, events, toSend, exitRan>>
    \* onExit ends. Then a succeeded run queues its children.
    \/ /\ pc[t] = "xhook"
       /\ IF HookCancelled(t)
          THEN /\ killed' = killed \cup {t}
               /\ UNCHANGED exitRan
          ELSE /\ exitRan' = exitRan \cup {t}
               /\ UNCHANGED killed
       /\ IF phase[t] = "succeeded"
          THEN Goto(t, "q") /\ toSend' = [toSend EXCEPT ![t] = Children(t)]
          ELSE Goto(t, "fpill") /\ UNCHANGED toSend
       /\ UNCHANGED <<phase, events, hookRan, hookSig>>
    \/ /\ pc[t] = "q" /\ toSend[t] /= {}
       /\ \E c \in toSend[t] :
            /\ SendEvent(c)
            /\ toSend' = [toSend EXCEPT ![t] = @ \ {c}]
       /\ UNCHANGED <<phase, pc, hookRan, killed, exitRan, hookSig>>
    \/ /\ pc[t] = "q" /\ toSend[t] = {} /\ Goto(t, "fpill")
       /\ UNCHANGED <<phase, toSend, hookRan, killed, events, exitRan, hookSig>>
    \/ /\ pc[t] = "fpill" /\ SendEvent(PILL) /\ Goto(t, "done")
       /\ UNCHANGED <<phase, toSend, hookRan, killed, exitRan, hookSig>>

Goroutine(t) ==
    /\ Step(t)
    /\ UNCHANGED <<mainPc, ctxDone, completed, sigs, graphHook, graphExit>>

-----------------------------------------------------------------------------
\* kit exited. Stutter here, so that TLC does not call it a deadlock.
Exited == mainPc = "done" /\ UNCHANGED vars

Next ==
    \/ RecvPill \/ RecvTask \/ Interrupted \/ Shutdown \/ Drain \/ Finish
    \/ GraphHookEnd \/ GraphExitEnd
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
    mainPc \in {"ghook", "gexit", "done"} => \A t \in Tasks : pc[t] \in {"unused", "done"}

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

\* Without an interrupt, each run that started, also a run that kit
\* cancelled (for example, B when A failed), had its onExit run to the end.
EveryExitRan ==
    (mainPc = "done" /\ ~interrupted) =>
        \A t \in Tasks : pc[t] /= "unused" => t \in exitRan

\* onExit of a run comes after its onSuccess or onFailure hook.
ExitAfterOutcomeHook ==
    \A t \in Tasks : (pc[t] = "xhook" /\ phase[t] \in Outcomes) =>
        (hookRan[t] = phase[t] \/ t \in killed)

\* A Ctrl-C does not stop the onExit of the run that it cancelled: only a
\* later Ctrl-C does. With one Ctrl-C, a run that ended after it was
\* cancelled had its onExit run to the end, if no hook of it ran when the
\* Ctrl-C came.
CancelledRunCleanedUp ==
    (mainPc = "done" /\ sigs <= 1) =>
        \A t \in Tasks : (phase[t] = "cancelled" /\ hookSig[t] = sigs) =>
            t \in exitRan

\* The graph onExit runs last, also after an interrupt.
GraphExitLast ==
    /\ mainPc = "done" => graphExit
    /\ graphExit => \A t \in Tasks : pc[t] \in {"unused", "done"}
=============================================================================
