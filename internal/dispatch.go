package internal

// childEvent is the event that queueChildren sends for a child when a
// parent succeeds or becomes ready. A plain string event (a root task, a
// watched file, a restart) always starts a run.
type childEvent string

// dispatches records, for each task, the gen of each parent when the main
// loop last started the task.
type dispatches map[string]map[string]int

// fresh tells if a child event for task must start a run: the task did not
// run yet, or a parent let it start again after the last run. Each parent
// that succeeds queues the child, so without this check a task with two
// parents can run twice (see tla/README.md).
func (d dispatches) fresh(task string, parentGens map[string]int) bool {
	seen, ok := d[task]
	if !ok {
		return true
	}
	for parent, gen := range parentGens {
		if gen > seen[parent] {
			return true
		}
	}
	return false
}

// record stores the parent gens of a run that the main loop starts.
func (d dispatches) record(task string, parentGens map[string]int) {
	d[task] = parentGens
}
