// Package shutdown drains scheduler channels while waiting for shutdown.
package shutdown

import "sync"

// Wait keeps consuming events and status updates until the workers finish.
// Workers that are blocked on sends can then reach their WaitGroup.Done calls.
func Wait[E, S any](workers *sync.WaitGroup, events <-chan E, status <-chan S) {
	drained := make(chan struct{})
	go func() {
		for {
			select {
			case <-drained:
				return
			case <-events:
			case <-status:
			}
		}
	}()
	workers.Wait()
	close(drained)
}

// checkWait models two workers sending to full scheduler queues during
// shutdown and checks that both sends complete before Wait returns.
// Payload values do not affect Wait, which discards them.
//
//lean:system
func checkWait() {
	events := make(chan int, 1)
	status := make(chan int, 1)
	sent := make(chan int, 2)
	events <- 1
	status <- 1

	var workers sync.WaitGroup
	workers.Add(2)
	go func() {
		defer workers.Done()
		events <- 2
		sent <- 1
	}()
	go func() {
		defer workers.Done()
		status <- 2
		sent <- 1
	}()
	Wait(&workers, events, status)
	for range 2 {
		select {
		case <-sent:
		default:
			panic("shutdown returned before both workers sent")
		}
	}
}
