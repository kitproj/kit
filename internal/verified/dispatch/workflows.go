package dispatch

import (
	"context"
	"sync"
)

// The models in this file are small workflows. They are not the code of
// RunSubgraph, but they call the same rules (Status, Enter, Start, Fatal and
// Finished). All but lateUpdate go from the first event to the exit. An event
// is a number: 0 asks whether kit can exit, and the others start a run of a
// task.
//
// The models leave out: the event for the exit after "waiting", which makes kit
// look at the state once more; events that the loop takes between cancel and
// its end; how shutdown.Wait drains the events; hooks, restarts, services, and
// stalled or skipped tasks.

// runJob models a run of a job that ends with result if nothing cancels it. If
// child is not 0, it is the event for the child of the job.
func runJob(ctx context.Context, wg *sync.WaitGroup, mu *sync.Mutex, status *Status, run int, result string, events chan<- int, child int) {
	started := Enter(ctx, mu)
	if started {
		status.Update(run, "waiting", "", false)
		if ctx.Err() != nil {
			published := status.Update(run, "cancelled", "", false)
			if published {
				events <- 0
			}
		} else {
			published := status.Update(run, result, "", result != "failed")
			if published {
				events <- 0
			}
			if child != 0 {
				events <- child
			}
		}
		mu.Unlock()
	}
	wg.Done()
	events <- 0
}

// chain is a job and its child. Kit must exit, and not before the child is
// done. The child must run once.
//
//lean:system
func chain() {
	events := make(chan int, 6)
	var parent, child Status
	var parentMu, childMu sync.Mutex
	var wg sync.WaitGroup
	ctx, cancel := context.WithCancel(context.Background())
	events <- 1

	last := []int{0}
	starts := 0
	exit := false
	for !exit {
		event := <-events
		switch event {
		case 0:
			exit = Finished([]Task{Task{child.Result(), true, "Never"}})
		case 1:
			run := parent.Begin()
			wg.Add(1)
			go runJob(ctx, &wg, &parentMu, &parent, run, "succeeded", events, 2)
		case 2:
			phase, generation := parent.Snapshot()
			if Start([]Parent{Parent{phase, generation, true}}, last, starts != 0, true) {
				last = []int{generation}
				starts++
				run := child.Begin()
				wg.Add(1)
				go runJob(ctx, &wg, &childMu, &child, run, "succeeded", events, 0)
			}
		}
	}
	cancel()
	wg.Wait()

	parentPhase, _ := parent.Snapshot()
	childPhase, _ := child.Snapshot()
	if parentPhase != "succeeded" || childPhase != "succeeded" || starts != 1 {
		panic("kit exits before the workflow is done")
	}
}

// changeAtExit is a job with a watched file that changes at any time, also
// when the job is done and kit is about to exit. If kit accepted the change, it
// must not exit with the result of the old run. The two runs have different
// results, so the model does not need the numbers of the runs to see this.
//
//lean:system
func changeAtExit() {
	events := make(chan int, 6)
	var status Status
	var mu sync.Mutex
	var wg sync.WaitGroup
	oldCtx, oldCancel := context.WithCancel(context.Background())
	newCtx, newCancel := context.WithCancel(context.Background())

	run := status.Begin()
	wg.Add(1)
	go runJob(oldCtx, &wg, &mu, &status, run, "succeeded", events, 0)
	go func() { events <- 1 }()

	changed := false
	exit := false
	for !exit {
		event := <-events
		switch event {
		case 0:
			exit = Finished([]Task{Task{status.Result(), true, "Never"}})
		case 1:
			changed = true
			oldCancel()
			run = status.Begin()
			wg.Add(1)
			go runJob(newCtx, &wg, &mu, &status, run, "skipped", events, 0)
		}
	}
	oldCancel()
	newCancel()
	wg.Wait()

	phase, _ := status.Snapshot()
	if changed && phase != "skipped" || !changed && phase != "succeeded" {
		panic("kit exits with the result of the old run")
	}
}

// failure is a job that fails and must not be restarted. Kit must exit, and
// the job must be a failure at the exit.
//
//lean:system
func failure() {
	events := make(chan int, 6)
	var status Status
	var mu sync.Mutex
	var wg sync.WaitGroup
	ctx, cancel := context.WithCancel(context.Background())

	run := status.Begin()
	wg.Add(1)
	go runJob(ctx, &wg, &mu, &status, run, "failed", events, 0)

	exit := false
	for !exit {
		<-events
		task := Task{status.Result(), true, "Never"}
		exit = Fatal(task) || Finished([]Task{task})
	}
	cancel()
	wg.Wait()

	phase, _ := status.Snapshot()
	if phase != "failed" {
		panic("kit hides a failure")
	}
}

// changeAfterFailure is a job that fails, with a watched file that changes at
// any time. If kit accepted the change, the result of the new run counts, and
// else the failure does.
//
//lean:system
func changeAfterFailure() {
	events := make(chan int, 6)
	var status Status
	var mu sync.Mutex
	var wg sync.WaitGroup
	oldCtx, oldCancel := context.WithCancel(context.Background())
	newCtx, newCancel := context.WithCancel(context.Background())

	run := status.Begin()
	wg.Add(1)
	go runJob(oldCtx, &wg, &mu, &status, run, "failed", events, 0)
	go func() { events <- 1 }()

	changed := false
	exit := false
	for !exit {
		event := <-events
		switch event {
		case 0:
			task := Task{status.Result(), true, "Never"}
			exit = Fatal(task) || Finished([]Task{task})
		case 1:
			changed = true
			oldCancel()
			run = status.Begin()
			wg.Add(1)
			go runJob(newCtx, &wg, &mu, &status, run, "succeeded", events, 0)
		}
	}
	oldCancel()
	newCancel()
	wg.Wait()

	phase, _ := status.Snapshot()
	if changed && phase != "succeeded" || !changed && phase != "failed" {
		panic("kit exits with the wrong result")
	}
}

// lateUpdate is a run with a readiness probe. The probe does not hold the lock
// of the task, so its update can come after a newer run published its state. It
// must not replace that state, and must not start the children.
//
//lean:system
func lateUpdate() {
	var status Status
	var wg sync.WaitGroup
	old := status.Begin()
	published := false
	wg.Add(1)
	go func() {
		published = status.Update(old, "running", "", true)
		wg.Done()
	}()

	run := status.Begin()
	status.Update(run, "failed", "", false)
	wg.Wait()

	phase, generation := status.Snapshot()
	if phase != "failed" {
		panic("an old run replaced the state of a new one")
	}
	if published && generation != 1 || !published && generation != 0 {
		panic("the children start if and only if the update counts")
	}
}
