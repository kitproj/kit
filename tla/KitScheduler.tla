---------------------------- MODULE KitScheduler ----------------------------
(***************************************************************************)
(* A model of the scheduler in internal/run.go.                            *)
(*                                                                         *)
(* It has:                                                                 *)
(*  - the main event loop (the `for { select { ... } }` in RunSubgraph),   *)
(*  - one goroutine for each dispatched task run,                          *)
(*  - node.mu, which lets only one run of a task go at a time,             *)
(*  - node.cancel, which the main loop calls before it starts a new run,   *)
(*  - the stall timer for each task (time.AfterFunc),                      *)
(*  - the bounded channels `events` and `statusEvents`.                    *)
(*                                                                         *)
(* The workflow is a diamond: A and B are jobs, C is a job that depends    *)
(* on A and B, and `kit C` requests C. Time is not modelled: any timer can *)
(* fire at any moment and any process can exit at any moment.              *)
(*                                                                         *)
(* Each Fix* constant turns on one possible fix, so that a config can show *)
(* the bug and a second config can show that the fix removes it.           *)
(***************************************************************************)
EXTENDS Naturals, Sequences, FiniteSets

CONSTANTS
    UI,          \* TRUE if the web UI reads statusEvents (port > 0)
    StatusCap,   \* capacity of statusEvents (100 in the code)
    StallTimer,  \* TRUE to model the stall timers
    MaxG,        \* bound on the number of task goroutines
    FixStall,    \* the stall timer reads and writes the phase in one step
    FixDedupe    \* the main loop drops an event for a task if no parent
                 \* succeeded again since the last run of that task started

Tasks     == {"A", "B", "C"}
Parents   == [t \in Tasks |-> IF t = "C" THEN {"A", "B"} ELSE {}]
Children(t) == {c \in Tasks : t \in Parents[c]}
Requested == {"C"}
EvCap     == 2 * Cardinality(Tasks)   \* make(chan any, len(nodes)*2)
PILL      == "pill"
G         == 1..MaxG
NoG       == 0

Phases == {"pending", "waiting", "running", "stalled",
           "succeeded", "cancelled"}

VARIABLES
    phase,      \* node.Phase
    armed,      \* the stall timer of the task is set and can fire
    timerPc,    \* where the stall timer callback is
    events,     \* the events channel
    status,     \* number of items in statusEvents
    mainPc,     \* where the main loop is
    ctxDone,    \* the root context is cancelled
    pc,         \* where each task goroutine is
    task,       \* the task of each goroutine
    cancelled,  \* goroutines whose context is cancelled
    toSend,     \* children that queueChildren has still to send
    holder,     \* the goroutine that holds node.mu, or NoG
    cancelReg,  \* the goroutine whose cancel is in node.cancel, or NoG
    wins,       \* number of successful runs of each task
    gen,        \* the same as wins; used by FixDedupe
    seen,       \* gen of the parents when the last run was dispatched
    dispatched, \* tasks that were dispatched at least once
    overflow    \* TRUE if the model ran out of goroutine ids

vars == <<phase, armed, timerPc, events, status, mainPc, ctxDone, pc, task,
          cancelled, toSend, holder, cancelReg, wins, gen, seen, dispatched,
          overflow>>

TypeOK ==
    /\ phase \in [Tasks -> Phases]
    /\ armed \in [Tasks -> BOOLEAN]
    /\ timerPc \in [Tasks -> {"idle", "set", "send"}]
    /\ status \in 0..StatusCap
    /\ Len(events) <= EvCap
    /\ mainPc \in {"loop", "drain", "done"}
    /\ holder \in [Tasks -> G \cup {NoG}]
    /\ cancelReg \in [Tasks -> G \cup {NoG}]

-----------------------------------------------------------------------------
(* Helpers *)

Cancelled(g) == g \in cancelled \/ ctxDone

\* A blocking send on a channel.
SendEvent(e) == Len(events) < EvCap /\ events' = Append(events, e)
SendStatus   == status < StatusCap /\ status' = status + 1

Goto(g, l) == pc' = [pc EXCEPT ![g] = l]

\* setNodeStatus sets the phase and resets the stall timer.
SetPhase(t, p) ==
    /\ phase' = [phase EXCEPT ![t] = p]
    /\ armed' = [armed EXCEPT ![t] = TRUE]

-----------------------------------------------------------------------------
Init ==
    /\ phase = [t \in Tasks |-> "pending"]
    /\ armed = [t \in Tasks |-> TRUE]
    /\ timerPc = [t \in Tasks |-> "idle"]
    \* the roots go in the channel in map order, which is random
    /\ events \in {<<"A", "B">>, <<"B", "A">>}
    /\ status = 0
    /\ mainPc = "loop"
    /\ ctxDone = FALSE
    /\ pc = [g \in G |-> "unused"]
    /\ task = [g \in G |-> "A"]
    /\ cancelled = {}
    /\ toSend = [g \in G |-> {}]
    /\ holder = [t \in Tasks |-> NoG]
    /\ cancelReg = [t \in Tasks |-> NoG]
    /\ wins = [t \in Tasks |-> 0]
    /\ gen = [t \in Tasks |-> 0]
    /\ seen = [t \in Tasks |-> [p \in Tasks |-> 0]]
    /\ dispatched = {}
    /\ overflow = FALSE

-----------------------------------------------------------------------------
(* The main loop *)

\* The poison pill: exit when all requested tasks are complete.
RecvPill ==
    /\ mainPc = "loop"
    /\ events /= <<>> /\ Head(events) = PILL
    /\ events' = Tail(events)
    /\ LET pending == {t \in Requested : phase[t] /= "succeeded"}
       IN ctxDone' = (ctxDone \/ pending = {})
    /\ UNCHANGED <<phase, armed, timerPc, status, mainPc, pc, task, cancelled,
                   toSend, holder, cancelReg, wins, gen, seen, dispatched,
                   overflow>>

\* node.blocked() for a job parent.
Blocked(t) == \E p \in Parents[t] : phase[p] \notin {"succeeded", "skipped"}

Fresh(t) == t \notin dispatched \/ \E p \in Parents[t] : gen[p] > seen[t][p]

\* A task name: cancel the current run, then start a goroutine.
RecvTask ==
    /\ mainPc = "loop"
    /\ events /= <<>> /\ Head(events) /= PILL
    /\ events' = Tail(events)
    /\ LET t == Head(events) IN
       IF Blocked(t) \/ (FixDedupe /\ ~Fresh(t))
       THEN UNCHANGED <<pc, task, cancelled, overflow, seen, dispatched>>
       ELSE
         /\ cancelled' = cancelled \cup
                (IF cancelReg[t] /= NoG THEN {cancelReg[t]} ELSE {})
         /\ seen' = [seen EXCEPT ![t] = [p \in Tasks |-> gen[p]]]
         /\ dispatched' = dispatched \cup {t}
         /\ IF \E g \in G : pc[g] = "unused"
            THEN LET g == CHOOSE g \in G : pc[g] = "unused" IN
                 /\ pc' = [pc EXCEPT ![g] = "lock"]
                 /\ task' = [task EXCEPT ![g] = t]
                 /\ UNCHANGED overflow
            ELSE /\ overflow' = TRUE
                 /\ UNCHANGED <<pc, task>>
    /\ UNCHANGED <<phase, armed, timerPc, status, mainPc, ctxDone, toSend,
                   holder, cancelReg, wins, gen>>

\* case <-ctx.Done(): start to drain the channels and wait for the group.
Shutdown ==
    /\ mainPc = "loop" /\ ctxDone
    /\ mainPc' = "drain"
    /\ UNCHANGED <<phase, armed, timerPc, events, status, ctxDone, pc, task,
                   cancelled, toSend, holder, cancelReg, wins, gen, seen,
                   dispatched, overflow>>

Drain ==
    /\ mainPc = "drain"
    /\ \/ events /= <<>> /\ events' = Tail(events) /\ UNCHANGED status
       \/ status > 0 /\ status' = status - 1 /\ UNCHANGED events
    /\ UNCHANGED <<phase, armed, timerPc, mainPc, ctxDone, pc, task,
                   cancelled, toSend, holder, cancelReg, wins, gen, seen,
                   dispatched, overflow>>

\* wg.Wait() returns.
Finish ==
    /\ mainPc = "drain"
    /\ \A g \in G : pc[g] \in {"unused", "done"}
    /\ \A t \in Tasks : timerPc[t] = "idle"
    /\ mainPc' = "done"
    /\ UNCHANGED <<phase, armed, timerPc, events, status, ctxDone, pc, task,
                   cancelled, toSend, holder, cancelReg, wins, gen, seen,
                   dispatched, overflow>>

\* The StartServer goroutine reads statusEvents.
UIRead ==
    /\ UI /\ status > 0
    /\ status' = status - 1
    /\ UNCHANGED <<phase, armed, timerPc, events, mainPc, ctxDone, pc, task,
                   cancelled, toSend, holder, cancelReg, wins, gen, seen,
                   dispatched, overflow>>

-----------------------------------------------------------------------------
(* A task goroutine. The labels follow the code in order:                  *)
(*   lock  node.mu.Lock()                                                  *)
(*   reg   node.setCancel(cancel)                                          *)
(*   w*    setNodeStatus("waiting"): phase, statusEvents, poison pill      *)
(*   r*    setNodeStatus("running", "job running")                         *)
(*   run   p.Run(ctx, ...)                                                 *)
(*   c*    setNodeStatus("cancelled")                                      *)
(*   s*    setNodeStatus("succeeded"), then queueChildren()                *)
(*   unlock, fpill  the deferred node.mu.Unlock() and poison pill          *)

GVars == <<events, status, phase, armed, pc, toSend, holder, cancelReg,
           wins, gen>>

Step(g) ==
    LET t == task[g] IN
    \/ /\ pc[g] = "lock" /\ holder[t] = NoG
       /\ holder' = [holder EXCEPT ![t] = g] /\ Goto(g, "reg")
       /\ UNCHANGED <<events, status, phase, armed, toSend, cancelReg, wins, gen>>
    \/ /\ pc[g] = "reg"
       /\ cancelReg' = [cancelReg EXCEPT ![t] = g] /\ Goto(g, "w1")
       /\ UNCHANGED <<events, status, phase, armed, toSend, holder, wins, gen>>
    \* setNodeStatus(node, "waiting", "")
    \/ /\ pc[g] = "w1" /\ SetPhase(t, "waiting") /\ Goto(g, "w2")
       /\ UNCHANGED <<events, status, toSend, holder, cancelReg, wins, gen>>
    \/ /\ pc[g] = "w2" /\ SendStatus /\ Goto(g, "w3")
       /\ UNCHANGED <<events, phase, armed, toSend, holder, cancelReg, wins, gen>>
    \/ /\ pc[g] = "w3" /\ SendEvent(PILL) /\ Goto(g, "r1")
       /\ UNCHANGED <<status, phase, armed, toSend, holder, cancelReg, wins, gen>>
    \* setNodeStatus(node, "running", "job running")
    \/ /\ pc[g] = "r1" /\ SetPhase(t, "running") /\ Goto(g, "r2")
       /\ UNCHANGED <<events, status, toSend, holder, cancelReg, wins, gen>>
    \/ /\ pc[g] = "r2" /\ SendStatus /\ Goto(g, "r3")
       /\ UNCHANGED <<events, phase, armed, toSend, holder, cancelReg, wins, gen>>
    \/ /\ pc[g] = "r3" /\ SendEvent(PILL) /\ Goto(g, "run")
       /\ UNCHANGED <<status, phase, armed, toSend, holder, cancelReg, wins, gen>>
    \* The process writes output: reset the timer, leave "stalled".
    \/ /\ pc[g] = "run"
       /\ (phase[t] = "stalled" \/ ~armed[t])
       /\ armed' = [armed EXCEPT ![t] = TRUE]
       /\ phase' = [phase EXCEPT ![t] =
                      IF @ = "stalled" THEN "running" ELSE @]
       /\ UNCHANGED <<events, status, pc, toSend, holder, cancelReg, wins, gen>>
    \* The process exits. A cancelled context kills it.
    \/ /\ pc[g] = "run"
       /\ Goto(g, IF Cancelled(g) THEN "c1" ELSE "s1")
       /\ UNCHANGED <<events, status, phase, armed, toSend, holder, cancelReg,
                      wins, gen>>
    \/ /\ pc[g] = "c1" /\ SetPhase(t, "cancelled") /\ Goto(g, "c2")
       /\ UNCHANGED <<events, status, toSend, holder, cancelReg, wins, gen>>
    \/ /\ pc[g] = "c2" /\ SendStatus /\ Goto(g, "c3")
       /\ UNCHANGED <<events, phase, armed, toSend, holder, cancelReg, wins, gen>>
    \/ /\ pc[g] = "c3" /\ SendEvent(PILL) /\ Goto(g, "unlock")
       /\ UNCHANGED <<status, phase, armed, toSend, holder, cancelReg, wins, gen>>
    \/ /\ pc[g] = "s1" /\ SetPhase(t, "succeeded") /\ Goto(g, "s2")
       /\ wins' = [wins EXCEPT ![t] = @ + 1]
       /\ gen' = [gen EXCEPT ![t] = @ + 1]
       /\ UNCHANGED <<events, status, toSend, holder, cancelReg>>
    \/ /\ pc[g] = "s2" /\ SendStatus /\ Goto(g, "s3")
       /\ UNCHANGED <<events, phase, armed, toSend, holder, cancelReg, wins, gen>>
    \/ /\ pc[g] = "s3" /\ SendEvent(PILL) /\ Goto(g, "q")
       /\ toSend' = [toSend EXCEPT ![g] = Children(t)]
       /\ UNCHANGED <<status, phase, armed, holder, cancelReg, wins, gen>>
    \* queueChildren()
    \/ /\ pc[g] = "q" /\ toSend[g] /= {}
       /\ \E c \in toSend[g] :
            /\ SendEvent(c)
            /\ toSend' = [toSend EXCEPT ![g] = @ \ {c}]
       /\ UNCHANGED <<status, phase, armed, pc, holder, cancelReg, wins, gen>>
    \/ /\ pc[g] = "q" /\ toSend[g] = {} /\ Goto(g, "unlock")
       /\ UNCHANGED <<events, status, phase, armed, toSend, holder, cancelReg,
                      wins, gen>>
    \* deferred: node.mu.Unlock(), wg.Done(), events <- poisonPill
    \/ /\ pc[g] = "unlock"
       /\ holder' = [holder EXCEPT ![t] = NoG] /\ Goto(g, "fpill")
       /\ UNCHANGED <<events, status, phase, armed, toSend, cancelReg, wins, gen>>
    \/ /\ pc[g] = "fpill" /\ SendEvent(PILL) /\ Goto(g, "done")
       /\ UNCHANGED <<status, phase, armed, toSend, holder, cancelReg, wins, gen>>

Goroutine(g) ==
    /\ Step(g)
    /\ UNCHANGED <<timerPc, mainPc, ctxDone, task, cancelled, seen,
                   dispatched, overflow>>

-----------------------------------------------------------------------------
(* The stall timer of a task (the time.AfterFunc callback in run.go).      *)
(* Without FixStall it reads the phase, then writes it in a second step.   *)

TimerFire(t) ==
    /\ StallTimer /\ armed[t] /\ timerPc[t] = "idle"
    /\ armed' = [armed EXCEPT ![t] = FALSE]
    /\ IF phase[t] \in {"running"}
       THEN IF FixStall
            THEN /\ phase' = [phase EXCEPT ![t] = "stalled"]
                 /\ timerPc' = [timerPc EXCEPT ![t] = "send"]
            ELSE /\ timerPc' = [timerPc EXCEPT ![t] = "set"]
                 /\ UNCHANGED phase
       ELSE UNCHANGED <<phase, timerPc>>
    /\ UNCHANGED <<events, status, mainPc, ctxDone, pc, task, cancelled,
                   toSend, holder, cancelReg, wins, gen, seen, dispatched,
                   overflow>>

TimerSet(t) ==
    /\ timerPc[t] = "set"
    /\ phase' = [phase EXCEPT ![t] = "stalled"]
    /\ timerPc' = [timerPc EXCEPT ![t] = "send"]
    /\ UNCHANGED <<armed, events, status, mainPc, ctxDone, pc, task,
                   cancelled, toSend, holder, cancelReg, wins, gen, seen,
                   dispatched, overflow>>

TimerSend(t) ==
    /\ timerPc[t] = "send" /\ SendStatus
    /\ timerPc' = [timerPc EXCEPT ![t] = "idle"]
    /\ UNCHANGED <<phase, armed, events, mainPc, ctxDone, pc, task,
                   cancelled, toSend, holder, cancelReg, wins, gen, seen,
                   dispatched, overflow>>

-----------------------------------------------------------------------------
\* kit exited. Stutter here, so that TLC does not call it a deadlock.
Exited == mainPc = "done" /\ UNCHANGED vars

Next ==
    \/ RecvPill \/ RecvTask \/ Shutdown \/ Drain \/ Finish \/ UIRead
    \/ \E g \in G : Goroutine(g)
    \/ \E t \in Tasks : TimerFire(t) \/ TimerSet(t) \/ TimerSend(t)
    \/ Exited

Spec == Init /\ [][Next]_vars

-----------------------------------------------------------------------------
(* Properties *)

\* node.mu works: two runs of one task never run at the same time.
NoConcurrentRun ==
    \A t \in Tasks :
        Cardinality({g \in G : task[g] = t /\ pc[g] = "run"}) <= 1

\* Nothing in this workflow watches files or restarts, so each job must
\* succeed at most once.
NoDoubleRun == \A t \in Tasks : wins[t] <= 1

\* The bound on goroutines is large enough for the result to be complete.
NoOverflow == ~overflow

\* With fair scheduling, kit eventually exits.
FairSpec == Spec /\ WF_vars(Next)
Terminates == <>(mainPc = "done")
=============================================================================
