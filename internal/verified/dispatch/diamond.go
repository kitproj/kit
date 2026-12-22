package dispatch

// diamond models the two parent completions of a shared child, with one
// successful run per parent. It uses the same Status update and snapshot
// methods, with their RWMutex, as the scheduler. Parent notifications can
// arrive in either order, including after both completions are visible.
//
//lean:system
//lean:always starts <= 1
func diamond() {
	events := make(chan int, 2)
	var left, right Status
	go finish(&left, events)
	go finish(&right, events)

	starts := 0
	previous := []int{0, 0}
	for range 2 {
		<-events
		leftPhase, leftGen := left.Snapshot()
		rightPhase, rightGen := right.Snapshot()
		if leftPhase == "succeeded" && rightPhase == "succeeded" {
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

func finish(p *Status, events chan<- int) {
	p.Update("succeeded", "", true)
	events <- 1
}
