package dispatch

import "sync"

// Status holds the state a parent publishes to the dispatcher.
type Status struct {
	// Mutex also guards other task data accessed alongside Phase and Message.
	Mutex sync.RWMutex `json:"-"`
	// Phase is the task's current execution state.
	Phase   string `json:"phase"`
	Message string `json:"message,omitempty"`
	// generation counts the times this task let its children start.
	generation int
	// run is the number of the newest run of the task.
	run int
}

// Begin makes a new run of the task the newest one, and returns its number.
// The scheduler calls it when it starts the run. The result of the run before
// it does not count from here on: the task is waiting.
func (s *Status) Begin() int {
	s.Mutex.Lock()
	s.run++
	s.Phase = "waiting"
	s.Message = ""
	run := s.run
	s.Mutex.Unlock()
	return run
}

// Update publishes the state of a run. It does nothing if a newer run
// replaced this one, and then it returns false.
func (s *Status) Update(run int, phase, message string, releasesChildren bool) bool {
	s.Mutex.Lock()
	if run != s.run {
		s.Mutex.Unlock()
		return false
	}
	s.Phase = phase
	s.Message = message
	// Another parent can queue a child event before this parent sends its
	// notification. Publish readiness and the generation in the same step.
	if releasesChildren {
		s.generation++
	}
	s.Mutex.Unlock()
	return true
}

func (s *Status) Snapshot() (string, int) {
	s.Mutex.RLock()
	defer s.Mutex.RUnlock()
	return s.Phase, s.generation
}
