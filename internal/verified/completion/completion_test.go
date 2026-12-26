package completion

import "testing"

// oldRule is the rule that RunSubgraph had before this package, with a map of
// the tasks to wait for.
func oldRule(tasks []Task) (finished, allComplete bool) {
	remaining, pending := map[int]bool{}, map[int]bool{}
	for i := range tasks {
		remaining[i], pending[i] = true, true
	}
	for i, t := range tasks {
		if t.Phase == "failed" && t.Restart == "Never" {
			continue
		}
		complete := false
		switch t.Phase {
		case "succeeded", "skipped":
			complete = true
		case "running", "stalled":
			complete = !t.IsJob
		}
		if complete {
			delete(remaining, i)
			if t.Restart != "Always" {
				delete(pending, i)
			}
		}
	}
	return len(pending) == 0, len(remaining) == 0
}

// TestSameAsOldRule compares with the old rule for each list of up to two
// tasks. Each task adds its own condition, so two are enough to see a loop
// that stops early or looks at the wrong one.
func TestSameAsOldRule(t *testing.T) {
	var all []Task
	for _, phase := range []string{"pending", "waiting", "starting", "running", "stalled", "succeeded", "skipped", "failed", "cancelled", ""} {
		for _, restart := range []string{"Always", "OnFailure", "Never"} {
			all = append(all, Task{phase, true, restart}, Task{phase, false, restart})
		}
	}
	lists := [][]Task{nil}
	for _, a := range all {
		lists = append(lists, []Task{a})
		for _, b := range all {
			lists = append(lists, []Task{a, b})
		}
	}
	for _, l := range lists {
		finished, allComplete := oldRule(l)
		if got := Finished(l); got != finished {
			t.Errorf("Finished(%v) = %v, want %v", l, got, finished)
		}
		if got := AllComplete(l); got != allComplete {
			t.Errorf("AllComplete(%v) = %v, want %v", l, got, allComplete)
		}
	}
}
