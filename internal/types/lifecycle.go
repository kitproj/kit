package types

// Lifecycle describes actions that the system should take in response to lifecycle events.
type Lifecycle struct {
	// OnSuccess is the name of the task to run after the task/graph succeeds.
	OnSuccess string `json:"onSuccess,omitempty"`
	// OnFailure is the name of the task to run after the task/graph fails.
	OnFailure string `json:"onFailure,omitempty"`
	// OnExit is the name of the task to run after the task/graph ends, whatever the result: it succeeded, failed or was cancelled (for example, by Ctrl-C).
	// It runs after OnSuccess or OnFailure. Use it to clean up.
	OnExit string `json:"onExit,omitempty"`
}

// GetOnSuccess returns the OnSuccess task name, or empty string if the Lifecycle is nil.
//
//lean:ensures l == nil ==> result == ""
//lean:ensures l != nil ==> result == l.OnSuccess
func (l *Lifecycle) GetOnSuccess() string {
	if l == nil {
		return ""
	}
	return l.OnSuccess
}

// GetOnFailure returns the OnFailure task name, or empty string if the Lifecycle is nil.
//
//lean:ensures l == nil ==> result == ""
//lean:ensures l != nil ==> result == l.OnFailure
func (l *Lifecycle) GetOnFailure() string {
	if l == nil {
		return ""
	}
	return l.OnFailure
}

// GetOnExit returns the OnExit task name, or empty string if the Lifecycle is nil.
//
//lean:ensures l == nil ==> result == ""
//lean:ensures l != nil ==> result == l.OnExit
func (l *Lifecycle) GetOnExit() string {
	if l == nil {
		return ""
	}
	return l.OnExit
}
