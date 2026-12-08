package hook

import "testing"

func TestGraphPhase(t *testing.T) {
	for _, tc := range []struct {
		failed, completed bool
		want              string
	}{
		{true, true, "failed"},
		{true, false, "failed"},
		{false, true, "succeeded"},
		{false, false, "cancelled"},
	} {
		if got := GraphPhase(tc.failed, tc.completed); got != tc.want {
			t.Errorf("GraphPhase(%v, %v) = %q, want %q", tc.failed, tc.completed, got, tc.want)
		}
	}
}
