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
	// begun is the number of the newest run that the scheduler accepted, and
	// published is the number of the newest run that published its state.
	begun     int
	published int
}

// Begin gives a new run of the task its number. The scheduler calls it when
// it accepts the run. The phase stays the one of the run before, until the new
// run publishes its own: it can have to wait for the old one, or never start.
func (s *Status) Begin() int {
	s.Mutex.Lock()
	s.begun++
	run := s.begun
	s.Mutex.Unlock()
	return run
}

// Update publishes the state of a run. It does nothing if a newer run
// published its state before, and then it returns false.
func (s *Status) Update(run int, phase, message string, releasesChildren bool) bool {
	s.Mutex.Lock()
	if run < s.published {
		s.Mutex.Unlock()
		return false
	}
	s.published = run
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

// Result gives the phase that decides whether kit can exit. The phase of an
// old run does not count if the scheduler accepted a newer one: the task waits.
func (s *Status) Result() string {
	s.Mutex.RLock()
	defer s.Mutex.RUnlock()
	if s.published != s.begun {
		return "waiting"
	}
	return s.Phase
}
