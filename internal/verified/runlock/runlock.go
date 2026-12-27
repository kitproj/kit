// Package runlock holds the scheduler's rule for replacing a run of a task.
package runlock

import (
	"context"
	"sync"
)

// Enter waits until no other run of the task holds mu, and reports whether
// this run can start. If a newer run or the shutdown cancelled this run while
// it waited, the run must not start, and mu is free again. After true, the
// caller must unlock mu.
func Enter(ctx context.Context, mu *sync.Mutex) bool {
	mu.Lock()
	if ctx.Err() != nil {
		mu.Unlock()
		return false
	}
	return true
}

// replace models the scheduler, which starts a run and then replaces it with a
// newer one. It checks that the two never run at once, that the old run does
// not start after the new one, and that the new one always runs.
//
//lean:system
//lean:always active <= 1
func replace() {
	var mu sync.Mutex
	var wg sync.WaitGroup
	active := 0
	newer := 0

	oldCtx, oldCancel := context.WithCancel(context.Background())
	wg.Add(1)
	go func() {
		defer wg.Done()
		started := Enter(oldCtx, &mu)
		if !started {
			return
		}
		if newer != 0 {
			panic("the old run started after the new one")
		}
		active++
		active--
		mu.Unlock()
	}()

	oldCancel()
	newCtx, newCancel := context.WithCancel(context.Background())
	wg.Add(1)
	go func() {
		defer wg.Done()
		started := Enter(newCtx, &mu)
		if !started {
			return
		}
		newer = 1
		active++
		active--
		mu.Unlock()
	}()

	wg.Wait()
	newCancel()
	if newer != 1 {
		panic("the new run did not run")
	}
}
