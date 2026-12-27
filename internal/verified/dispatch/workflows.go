package dispatch

import (
	"context"
	"sync"
)

// The models in this file are small workflows from the first event to the
// exit. The loop and the goroutines have the shape of RunSubgraph, and use the
// same Status, Enter, Start, Fatal and Finished. An event is a number: 0 asks
// whether kit can exit, and the others start a run of a task.

// runJob models a run of a job that succeeds if nothing cancels it. If child
// is not 0, it is the event for the child of the job.
func runJob(ctx context.Context, wg *sync.WaitGroup, mu *sync.Mutex, status *Status, run int, events chan<- int, child int) {
	started := Enter(ctx, mu)
	if started {
		status.Update(run, "waiting", "", false)
		if ctx.Err() != nil {
			status.Update(run, "cancelled", "", false)
		} else {
			status.Update(run, "succeeded", "", true)
			if child != 0 {
				events <- child
			}
		}
		events <- 0
		mu.Unlock()
	}
	wg.Done()
	events <- 0
}

// chain is a job and its child. Kit must exit, and not before the child is
// done. The child must run once, after its parent.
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
			go runJob(ctx, &wg, &parentMu, &parent, run, events, 2)
		case 2:
			phase, generation := parent.Snapshot()
			if Start([]Parent{Parent{phase, generation, true}}, last, starts != 0, true) {
				last = []int{generation}
				starts++
				run := child.Begin()
				wg.Add(1)
				go runJob(ctx, &wg, &childMu, &child, run, events, 0)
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
// must not exit with the result of the old run.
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
	go runJob(oldCtx, &wg, &mu, &status, run, events, 0)
	go func() { events <- 1 }()

	exit := false
	for !exit {
		event := <-events
		switch event {
		case 0:
			exit = Finished([]Task{Task{status.Result(), true, "Never"}})
		case 1:
			oldCancel()
			run = status.Begin()
			wg.Add(1)
			go runJob(newCtx, &wg, &mu, &status, run, events, 0)
		}
	}
	// No newer run is on its way, so this is the run that succeeded.
	if status.Update(run-1, "failed", "", false) {
		panic("kit exits with the result of the old run")
	}
	oldCancel()
	newCancel()
	wg.Wait()
}

// failure is a job that fails and must not be restarted, with a watched file
// that changes at any time. Kit must exit. If it did not accept the change,
// the job failed.
//
//lean:system
func failure() {
	events := make(chan int, 6)
	var status Status
	var mu sync.Mutex
	var wg sync.WaitGroup
	oldCtx, oldCancel := context.WithCancel(context.Background())
	newCtx, newCancel := context.WithCancel(context.Background())

	run := status.Begin()
	wg.Add(1)
	go runFailure(oldCtx, &wg, &mu, &status, run, events)
	go func() { events <- 1 }()

	exit := false
	for !exit {
		event := <-events
		switch event {
		case 0:
			task := Task{status.Result(), true, "Never"}
			exit = Fatal(task) || Finished([]Task{task})
		case 1:
			oldCancel()
			run = status.Begin()
			wg.Add(1)
			go runJob(newCtx, &wg, &mu, &status, run, events, 0)
		}
	}
	oldCancel()
	newCancel()
	wg.Wait()

	phase, _ := status.Snapshot()
	if run == 1 && phase != "failed" || run == 2 && phase != "succeeded" {
		panic("kit exits with the wrong result")
	}
}

// runFailure models a run of a job that fails.
func runFailure(ctx context.Context, wg *sync.WaitGroup, mu *sync.Mutex, status *Status, run int, events chan<- int) {
	started := Enter(ctx, mu)
	if started {
		status.Update(run, "failed", "", false)
		events <- 0
		mu.Unlock()
	}
	wg.Done()
	events <- 0
}
