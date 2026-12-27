package dispatch

// diamond models the two parent completions of a shared child, with one
// successful run per parent. It uses the same Status and Start as the
// scheduler. Parent notifications can arrive in either order, including after
// both completions are visible. The child must start once.
//
//lean:system
//lean:always starts <= 1
func diamond() {
	events := make(chan int, 2)
	var left, right Status
	go finish(&left, events)
	go finish(&right, events)

	starts := 0
	last := []int{0, 0}
	for range 2 {
		<-events
		leftPhase, leftGen := left.Snapshot()
		rightPhase, rightGen := right.Snapshot()
		parents := []Parent{Parent{leftPhase, leftGen, true}, Parent{rightPhase, rightGen, true}}
		start := Start(parents, last, starts != 0, true)
		if start {
			last = []int{leftGen, rightGen}
			starts++
		}
	}
	if starts != 1 {
		panic("the shared child must start once")
	}
}

func finish(p *Status, events chan<- int) {
	run := p.Begin()
	p.Update(run, "succeeded", "", true)
	events <- 1
}

// rerun models a parent that runs twice, because a file that it watches
// changed. The scheduler can see an event late, when the parent runs again or
// has already finished again. The child must not miss the second run of the
// parent, and it must not start more often than the parent finished: the third
// event says nothing new.
//
//lean:system
//lean:always starts <= 2
func rerun() {
	events := make(chan int, 3)
	var parent Status
	go finishTwice(&parent, events)

	starts := 0
	last := []int{0}
	for range 3 {
		<-events
		phase, gen := parent.Snapshot()
		parents := []Parent{Parent{phase, gen, true}}
		start := Start(parents, last, starts != 0, true)
		if start {
			last = []int{gen}
			starts++
		}
	}
	if last[0] != 2 {
		panic("the child did not see the last run of the parent")
	}

	// kit must not exit with this result after it accepts a new run
	result := parent.Result()
	if result != "succeeded" {
		panic("the last run of the parent succeeded")
	}
	parent.Begin()
	result = parent.Result()
	if result == "succeeded" {
		panic("the new run has no result yet")
	}
}

func finishTwice(p *Status, events chan<- int) {
	run := p.Begin()
	p.Update(run, "succeeded", "", true)
	events <- 1
	run = p.Begin()
	p.Update(run, "waiting", "", false)
	p.Update(run, "succeeded", "", true)
	events <- 1
	events <- 1
}
