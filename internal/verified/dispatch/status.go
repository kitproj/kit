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
}

func (s *Status) Update(phase, message string, releasesChildren bool) {
	s.Mutex.Lock()
	s.Phase = phase
	s.Message = message
	// Another parent can queue a child event before this parent sends its
	// notification. Publish readiness and the generation in the same step.
	if releasesChildren {
		s.generation++
	}
	s.Mutex.Unlock()
}

func (s *Status) Snapshot() (string, int) {
	s.Mutex.RLock()
	defer s.Mutex.RUnlock()
	return s.Phase, s.generation
}
