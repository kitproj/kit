package types

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

type Strings []string

func (p *Strings) UnmarshalJSON(data []byte) error {
	if data[0] == '[' {
		var x []string
		if err := json.Unmarshal(data, &x); err != nil {
			return err
		}
		for _, s := range x {
			*p = append(*p, s)
		}
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	r := csv.NewReader(bytes.NewBufferString(s))
	r.Comma = ' '
	x, err := r.Read()
	if errors.Is(err, io.EOF) {
		return fmt.Errorf("empty string: give at least one value, or omit the field")
	}
	if err != nil {
		return fmt.Errorf("failed to read string (use double-quotes, not single-quotes): %w", err)
	}
	for _, s := range x {
		*p = append(*p, s)
	}
	return nil
}

//lean:may_panic
func (p Strings) String() string {
	return strings.Join(p, " ")
}
