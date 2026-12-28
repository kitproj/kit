// Package dispatch is the core of the scheduler: when a task starts, when a new
// run replaces an old one, and when kit exits. go2lean proves the rules, and
// checks them together in the models of small workflows.
package dispatch

// Parent is what the rule needs to know about a task that another one
// depends on.
type Parent struct {
	Phase string
	// Generation counts the times that the parent let its children start.
	Generation int
	IsJob      bool
}

// Blocked reports whether a task in the given phase blocks the tasks that depend on it.
// A running or stalled task blocks only if it is a job (a service is "up" while running).
// Finished phases never block; every other phase (pending, waiting, starting, failed, ...) does.
//
//lean:ensures result == !(phase == "succeeded" || phase == "skipped" || (!isJob && (phase == "running" || phase == "stalled")))
func Blocked(phase string, isJob bool) bool {
	if phase == "running" || phase == "stalled" {
		return isJob
	}
	return phase != "succeeded" && phase != "skipped"
}

// Ready reports whether no parent blocks the task.
//
//lean:ensures result == (forall i int :: 0 <= i && i < len(parents) ==> (parents[i].Phase == "succeeded" || parents[i].Phase == "skipped" || (!parents[i].IsJob && (parents[i].Phase == "running" || parents[i].Phase == "stalled"))))
func Ready(parents []Parent) bool {
	//lean:invariant 0 <= i && i <= len(parents)
	//lean:invariant forall j int :: 0 <= j && j < i ==> (parents[j].Phase == "succeeded" || parents[j].Phase == "skipped" || (!parents[j].IsJob && (parents[j].Phase == "running" || parents[j].Phase == "stalled")))
	//lean:decreases len(parents) - i
	for i := 0; i < len(parents); i++ {
		blocked := Blocked(parents[i].Phase, parents[i].IsJob)
		if blocked {
			return false
		}
	}
	return true
}

// Fresh reports whether a parent let its children start since the task last
// started. last has the generation of each parent at that start.
//
//lean:requires len(last) == len(parents)
//lean:ensures result == !(forall i int :: 0 <= i && i < len(parents) ==> parents[i].Generation <= last[i])
func Fresh(parents []Parent, last []int) bool {
	//lean:invariant 0 <= i && i <= len(parents)
	//lean:invariant forall j int :: 0 <= j && j < i ==> parents[j].Generation <= last[j]
	//lean:decreases len(parents) - i
	for i := 0; i < len(parents); i++ {
		if parents[i].Generation > last[i] {
			return true
		}
	}
	return false
}

// Start reports whether an event starts a run of the task. No parent can
// block it. An event from a parent (fromParent) must also be news: the task
// did not start yet, or a parent let its children start again since then. If
// not, another parent queued the task for the same runs of the parents.
//
//lean:requires dispatched ==> len(last) == len(parents)
//lean:ensures (exists i int :: 0 <= i && i < len(parents) && !(parents[i].Phase == "succeeded" || parents[i].Phase == "skipped" || (!parents[i].IsJob && (parents[i].Phase == "running" || parents[i].Phase == "stalled")))) ==> !result
//lean:ensures (forall i int :: 0 <= i && i < len(parents) ==> (parents[i].Phase == "succeeded" || parents[i].Phase == "skipped" || (!parents[i].IsJob && (parents[i].Phase == "running" || parents[i].Phase == "stalled")))) ==> result == (!fromParent || !dispatched || !(forall i int :: 0 <= i && i < len(parents) ==> parents[i].Generation <= last[i]))
func Start(parents []Parent, last []int, dispatched, fromParent bool) bool {
	ready := Ready(parents)
	if !ready {
		return false
	}
	if !fromParent || !dispatched {
		return true
	}
	fresh := Fresh(parents, last)
	return fresh
}
