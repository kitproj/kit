// Package completion holds the verified choice of whether kit can exit.
package completion

// Task is what the choice needs to know about one task.
type Task struct {
	Phase   string
	IsJob   bool
	Restart string
}

// Fatal reports whether the task makes kit exit at once: it failed and must
// not be restarted.
//
//lean:ensures result == (t.Phase == "failed" && t.Restart == "Never")
func Fatal(t Task) bool {
	return t.Phase == "failed" && t.Restart == "Never"
}

// Complete reports whether the task has done what was asked of it. A job is
// complete when it succeeded or was skipped. A service is also complete while
// it runs.
//
//lean:ensures result == (t.Phase == "succeeded" || t.Phase == "skipped" || (!t.IsJob && (t.Phase == "running" || t.Phase == "stalled")))
func Complete(t Task) bool {
	switch t.Phase {
	case "succeeded", "skipped":
		return true
	case "running", "stalled":
		return !t.IsJob
	default:
		return false
	}
}

// AllComplete reports whether each requested task is complete.
//
//lean:ensures result == (forall i int :: 0 <= i && i < len(requested) ==> (requested[i].Phase == "succeeded" || requested[i].Phase == "skipped" || (!requested[i].IsJob && (requested[i].Phase == "running" || requested[i].Phase == "stalled"))))
func AllComplete(requested []Task) bool {
	//lean:invariant 0 <= i && i <= len(requested)
	//lean:invariant forall j int :: 0 <= j && j < i ==> (requested[j].Phase == "succeeded" || requested[j].Phase == "skipped" || (!requested[j].IsJob && (requested[j].Phase == "running" || requested[j].Phase == "stalled")))
	//lean:decreases len(requested) - i
	for i := 0; i < len(requested); i++ {
		if !Complete(requested[i]) {
			return false
		}
	}
	return true
}

// Finished reports whether kit can exit: each requested task is complete, and
// none of them must always be restarted.
//
//lean:ensures result == (forall i int :: 0 <= i && i < len(requested) ==> requested[i].Restart != "Always" && (requested[i].Phase == "succeeded" || requested[i].Phase == "skipped" || (!requested[i].IsJob && (requested[i].Phase == "running" || requested[i].Phase == "stalled"))))
func Finished(requested []Task) bool {
	//lean:invariant 0 <= i && i <= len(requested)
	//lean:invariant forall j int :: 0 <= j && j < i ==> requested[j].Restart != "Always" && (requested[j].Phase == "succeeded" || requested[j].Phase == "skipped" || (!requested[j].IsJob && (requested[j].Phase == "running" || requested[j].Phase == "stalled")))
	//lean:decreases len(requested) - i
	for i := 0; i < len(requested); i++ {
		if requested[i].Restart == "Always" || !Complete(requested[i]) {
			return false
		}
	}
	return true
}
