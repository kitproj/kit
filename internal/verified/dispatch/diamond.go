package dispatch

import "sync"

// diamond models the two parent completions of a shared child, with one
// successful run per parent. The scheduler reads each parent's readiness
// and generation under one lock. Parent notifications can arrive in either
// order, including after the dispatcher has already seen both completions.
//
//lean:system
//lean:always starts <= 1
func diamond() {
	events := make(chan int, 2)
	var left, right parent
	go finish(&left, events)
	go finish(&right, events)

	starts := 0
	previous := []int{0, 0}
	for range 2 {
		<-events
		leftReady, leftGen := snapshot(&left)
		rightReady, rightGen := snapshot(&right)
		if leftReady && rightReady {
			current := []int{leftGen, rightGen}
			fresh := Fresh(previous, current, starts != 0)
			if fresh {
				previous = []int{leftGen, rightGen}
				starts++
			}
		}
	}
	if starts != 1 {
		panic("the shared child must start once")
	}
}

type parent struct {
	mu    sync.Mutex
	ready bool
	gen   int
}

func finish(p *parent, events chan<- int) {
	p.mu.Lock()
	p.gen++
	p.ready = true
	p.mu.Unlock()
	events <- 1
}

func snapshot(p *parent) (bool, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ready, p.gen
}
