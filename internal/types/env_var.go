package types

import (
	"encoding/json"
	"fmt"

	"github.com/kitproj/kit/internal/verified/envvar"
)

// A environment variable.
type EnvVar struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

//lean:may_panic
func (v EnvVar) String() (string, error) {
	return fmt.Sprintf("%s=%s", v.Name, v.Value), nil
}

//lean:requires v != nil
func (v *EnvVar) Unstring(s string) error {
	// split at the first '=' (the index is formally verified with go2lean)
	i := envvar.IndexEq(s)
	if i < 0 {
		return fmt.Errorf("invalid EnvVar string %q", s)
	}
	v.Name = s[:i]
	v.Value = s[i+1:]
	return nil
}

func (v *EnvVar) UnmarshalJSON(data []byte) error {
	if data[0] == '{' {
		var x struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		}
		if err := json.Unmarshal(data, &x); err != nil {
			return err
		}
		v.Name = x.Name
		v.Value = x.Value
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	return v.Unstring(s)
}

//lean:may_panic
func (v EnvVar) MarshalJSON() ([]byte, error) {
	s, err := v.String()
	if err != nil {
		return nil, err
	}
	return json.Marshal(s)
}
