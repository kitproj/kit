---------------------------- MODULE KitProcess ----------------------------
(*
 A model of one run of a host job in kit (internal/proc/host.go), for
 issue #48: "`yarn install` sometimes runs for ever inside kit".

 kit gives the command an io.Writer, not a file, for stdout and stderr. Thus
 os/exec makes a pipe, and a goroutine (the copier) copies from the pipe to
 the writer. cmd.Wait returns only when the process exited AND the copier
 read EOF. A pipe gives EOF only when all the processes that hold the write
 end closed it. The leader (yarn) can start a child (a daemon) that holds
 the write end and does not exit, for example a build server that a
 postinstall script starts. Then Wait does not return, the job stays
 "running" for ever, and kit shows the last line of output.

 After Wait returns, Run's deferred cancel signals the process group
 (host.stop), which stops a daemon in the group. Thus, the daemon also stops
 kit from stopping the daemon.

 The fix (FixWaitDelay) is cmd.WaitDelay: when Wait sees that the leader
 exited (or the context is done), a timer starts. When it fires, os/exec
 closes the read end of the pipe, the copier stops and Wait returns.

 The model has no time. "The delay is longer than the time to copy what the
 leader wrote" is the guard of DelayFire: the timer fires only when no
 output of the leader is in the pipe. Output of a daemon after the leader
 exits can be lost, as in a terminal that closed.
*)
EXTENDS Naturals, Sequences

CONSTANTS
  FixWaitDelay,  \* TRUE: cmd.WaitDelay is set
  MaxOut,        \* the number of chunks that the leader writes, at most
  Cap            \* the capacity of the pipe, in chunks

VARIABLES
  leader,     \* "running" or "exited"
  daemon,     \* "none", "running" or "exited"
  inGroup,    \* TRUE if the daemon stays in the process group (no setsid)
  writers,    \* the processes that hold the write end of the pipe
  pipe,       \* the chunks in the pipe: "L" (leader) or "D" (daemon)
  readOpen,   \* TRUE until os/exec closes the read end (WaitDelay)
  copier,     \* "reading" or "done"
  written,    \* the chunks that the leader wrote
  copied,     \* the chunks of the leader that the copier gave to kit
  wait,       \* "waiting" or "returned": cmd.Wait in host.Run
  cancelled,  \* TRUE when the context of the run is done (Ctrl+C)
  groupKilled \* TRUE when host.stop signalled the process group

vars == <<leader, daemon, inGroup, writers, pipe, readOpen, copier, written,
          copied, wait, cancelled, groupKilled>>

TypeOK ==
  /\ leader \in {"running", "exited"}
  /\ daemon \in {"none", "running", "exited"}
  /\ inGroup \in BOOLEAN
  /\ writers \subseteq {"leader", "daemon"}
  /\ pipe \in Seq({"L", "D"}) /\ Len(pipe) <= Cap
  /\ readOpen \in BOOLEAN
  /\ copier \in {"reading", "done"}
  /\ written \in 0..MaxOut /\ copied \in 0..MaxOut
  /\ wait \in {"waiting", "returned"}
  /\ cancelled \in BOOLEAN /\ groupKilled \in BOOLEAN

Init ==
  /\ leader = "running"
  /\ daemon = "none"
  /\ inGroup \in BOOLEAN
  /\ writers = {"leader"}
  /\ pipe = <<>>
  /\ readOpen = TRUE
  /\ copier = "reading"
  /\ written = 0 /\ copied = 0
  /\ wait = "waiting"
  /\ cancelled = FALSE /\ groupKilled = FALSE

\* the leader writes a line; a full pipe blocks it
LeaderWrite ==
  /\ leader = "running" /\ written < MaxOut
  /\ readOpen /\ Len(pipe) < Cap
  /\ pipe' = Append(pipe, "L")
  /\ written' = written + 1
  /\ UNCHANGED <<leader, daemon, inGroup, writers, readOpen, copier, copied,
                 wait, cancelled, groupKilled>>

\* the leader starts a child, which inherits stdout and stderr
Spawn ==
  /\ leader = "running" /\ daemon = "none"
  /\ daemon' = "running"
  /\ writers' = writers \cup {"daemon"}
  /\ UNCHANGED <<leader, inGroup, pipe, readOpen, copier, written, copied,
                 wait, cancelled, groupKilled>>

LeaderExit ==
  /\ leader = "running"
  /\ leader' = "exited"
  /\ writers' = writers \ {"leader"}
  /\ UNCHANGED <<daemon, inGroup, pipe, readOpen, copier, written, copied,
                 wait, cancelled, groupKilled>>

DaemonWrite ==
  /\ daemon = "running" /\ readOpen /\ Len(pipe) < Cap
  /\ pipe' = Append(pipe, "D")
  /\ UNCHANGED <<leader, daemon, inGroup, writers, readOpen, copier, written,
                 copied, wait, cancelled, groupKilled>>

\* the daemon can exit, but nothing makes it (no fairness)
DaemonExit ==
  /\ daemon = "running"
  /\ daemon' = "exited"
  /\ writers' = writers \ {"daemon"}
  /\ UNCHANGED <<leader, inGroup, pipe, readOpen, copier, written, copied,
                 wait, cancelled, groupKilled>>

\* the copier reads a chunk and writes it to kit's writer
Copy ==
  /\ copier = "reading" /\ readOpen /\ pipe # <<>>
  /\ copied' = IF Head(pipe) = "L" THEN copied + 1 ELSE copied
  /\ pipe' = Tail(pipe)
  /\ UNCHANGED <<leader, daemon, inGroup, writers, readOpen, copier, written,
                 wait, cancelled, groupKilled>>

\* read returns EOF: the pipe is empty and no process holds the write end
CopyEOF ==
  /\ copier = "reading" /\ readOpen /\ pipe = <<>> /\ writers = {}
  /\ copier' = "done"
  /\ UNCHANGED <<leader, daemon, inGroup, writers, pipe, readOpen, written,
                 copied, wait, cancelled, groupKilled>>

\* read returns an error: os/exec closed the read end
CopyClosed ==
  /\ copier = "reading" /\ ~readOpen
  /\ copier' = "done"
  /\ UNCHANGED <<leader, daemon, inGroup, writers, pipe, readOpen, written,
                 copied, wait, cancelled, groupKilled>>

\* the WaitDelay timer fires; see the comment at the top for the guard
DelayFire ==
  /\ FixWaitDelay
  /\ wait = "waiting" /\ readOpen
  /\ leader = "exited" \/ cancelled
  /\ \A i \in 1..Len(pipe) : pipe[i] # "L"
  /\ readOpen' = FALSE
  /\ pipe' = <<>>
  /\ UNCHANGED <<leader, daemon, inGroup, writers, copier, written, copied,
                 wait, cancelled, groupKilled>>

\* cmd.Wait returns: the process exited and the copier is done
WaitReturn ==
  /\ wait = "waiting" /\ leader = "exited" /\ copier = "done"
  /\ wait' = "returned"
  /\ UNCHANGED <<leader, daemon, inGroup, writers, pipe, readOpen, copier,
                 written, copied, cancelled, groupKilled>>

StopGroup ==
  /\ groupKilled' = TRUE
  /\ IF inGroup /\ daemon = "running"
       THEN /\ daemon' = "exited"
            /\ writers' = writers \ {"daemon", "leader"}
       ELSE /\ daemon' = daemon
            /\ writers' = writers \ {"leader"}
  /\ leader' = "exited"

\* Ctrl+C: exec.CommandContext kills the leader, and host.stop signals the
\* process group
Cancel ==
  /\ ~cancelled /\ wait = "waiting"
  /\ cancelled' = TRUE
  /\ StopGroup
  /\ UNCHANGED <<inGroup, pipe, readOpen, copier, written, copied, wait>>

\* Run returns, its deferred cancel runs host.stop
StopAfterWait ==
  /\ wait = "returned" /\ ~groupKilled
  /\ StopGroup
  /\ UNCHANGED <<inGroup, pipe, readOpen, copier, written, copied, wait,
                 cancelled>>

Next ==
  \/ LeaderWrite \/ Spawn \/ LeaderExit \/ DaemonWrite \/ DaemonExit
  \/ Copy \/ CopyEOF \/ CopyClosed \/ DelayFire \/ WaitReturn
  \/ Cancel \/ StopAfterWait
  \/ (wait = "returned" /\ groupKilled /\ UNCHANGED vars)

\* The leader (yarn) exits in the end. A daemon and the person (Ctrl+C) do
\* not have to do anything. kit's own steps are fair.
Spec ==
  /\ Init /\ [][Next]_vars
  /\ WF_vars(LeaderExit)
  /\ WF_vars(Copy) /\ WF_vars(CopyEOF) /\ WF_vars(CopyClosed)
  /\ WF_vars(DelayFire) /\ WF_vars(WaitReturn) /\ WF_vars(StopAfterWait)

-----------------------------------------------------------------------------
\* Safety: when Wait returns, kit has all the output of the leader, unless
\* the person cancelled the run.
NoLostOutput == (wait = "returned" /\ ~cancelled) => copied = written

\* Liveness: the job ends when its command ends (issue #48).
JobEnds == <>(wait = "returned")

\* Liveness: kit does not leave a daemon of the job in its process group.
NoLeakInGroup == <>[](daemon = "running" => ~inGroup)
=============================================================================
