// Package dispatch holds the scheduler's rule for deduplicating child events.
package dispatch

// Fresh reports whether a parent notification warrants starting a child.
// Both snapshots use the child's fixed DAG parent order. A child that has
// already been dispatched can start again if any parent generation advanced.
func Fresh(previous, current []int, dispatched bool) bool {
	if !dispatched {
		return true
	}
	for i, gen := range current {
		if gen > previous[i] {
			return true
		}
	}
	return false
}
