// Package hook holds the verified choice of which lifecycle hook to run.
package hook

// ForTask returns the name of the hook task to run when a run of a task ends.
// A run that failed gets onFailure, and a run that succeeded gets onSuccess.
// An empty name means that no hook runs.
//
//lean:ensures failed ==> result == onFailure
//lean:ensures !failed ==> result == onSuccess
func ForTask(failed bool, onSuccess, onFailure string) string {
	if failed {
		return onFailure
	}
	return onSuccess
}

// ForGraph returns the name of the graph hook task to run when kit exits.
// A failure has priority: if a task failed, only onFailure runs.
// onSuccess runs only if all the requested tasks completed and no task failed.
// If kit stops for a different reason (for example, an interrupt), no hook runs.
//
//lean:ensures failed ==> result == onFailure
//lean:ensures (!failed && completed) ==> result == onSuccess
//lean:ensures (!failed && !completed) ==> result == ""
func ForGraph(failed, completed bool, onSuccess, onFailure string) string {
	if failed {
		return onFailure
	}
	if completed {
		return onSuccess
	}
	return ""
}
