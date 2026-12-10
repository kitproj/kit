package types

import (
	"encoding/json"
	"fmt"
	"strings"
)

type TaskType string

const (
	TaskTypeJob     TaskType = "Job"
	TaskTypeService TaskType = "Service"
)

// normalize returns the canonical spelling of a task type: "service" and "job"
// are matched case-insensitively. Any other value is returned unchanged.
func (t TaskType) normalize() TaskType {
	switch {
	case strings.EqualFold(string(t), string(TaskTypeService)):
		return TaskTypeService
	case strings.EqualFold(string(t), string(TaskTypeJob)):
		return TaskTypeJob
	}
	return t
}

// UnmarshalJSON accepts "service" or "job" in any case, and rejects any other value.
func (t *TaskType) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	x := TaskType(s).normalize()
	switch x {
	case "", TaskTypeService, TaskTypeJob:
		*t = x
		return nil
	}
	return fmt.Errorf("invalid task type %q: must be \"service\" or \"job\"", s)
}
