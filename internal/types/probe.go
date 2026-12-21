package types

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"time"
)

// A probe to check if the task is alive, it will be restarted if not.
type Probe struct {
	// The action to perform.
	TCPSocket *TCPSocketAction `json:"tcpSocket,omitempty"`
	// The action to perform.
	HTTPGet *HTTPGetAction `json:"httpGet,omitempty"`
	// Number of seconds after the process has started before the probe is initiated.
	InitialDelaySeconds int32 `json:"initialDelaySeconds,omitempty"`
	// How often (in seconds) to perform the probe.
	PeriodSeconds int32 `json:"periodSeconds,omitempty"`
	// Minimum consecutive successes for the probe to be considered successful after having failed.
	SuccessThreshold int32 `json:"successThreshold,omitempty"`
	// Minimum consecutive failures for the probe to be considered failed after having succeeded.
	FailureThreshold int32 `json:"failureThreshold,omitempty"`
}

func (p *Probe) UnmarshalJSON(data []byte) error {
	if data[0] == '{' {
		x := struct {
			TCPSocket           *TCPSocketAction `json:"tcpSocket,omitempty"`
			HTTPGet             *HTTPGetAction   `json:"httpGet,omitempty"`
			InitialDelaySeconds int32            `json:"initialDelaySeconds,omitempty"`
			PeriodSeconds       int32            `json:"periodSeconds,omitempty"`
			SuccessThreshold    int32            `json:"successThreshold,omitempty"`
			FailureThreshold    int32            `json:"failureThreshold,omitempty"`
		}{}
		if err := json.Unmarshal(data, &x); err != nil {
			return err
		}
		p.TCPSocket = x.TCPSocket
		p.HTTPGet = x.HTTPGet
		p.InitialDelaySeconds = x.InitialDelaySeconds
		p.PeriodSeconds = x.PeriodSeconds
		p.SuccessThreshold = x.SuccessThreshold
		p.FailureThreshold = x.FailureThreshold
		return p.validate()
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	return p.Unstring(s)
}

//lean:may_panic
func (p Probe) MarshalJSON() ([]byte, error) {
	return json.Marshal(p.String())
}

//lean:may_panic
func (p Probe) String() string {
	return p.URL().String()
}

func (p *Probe) Unstring(s string) error {
	u, err := url.Parse(s)
	if err != nil {
		return err
	}
	port, err := parsePort(u.Port())
	if err != nil {
		return err
	}
	q := u.Query()
	successThreshold, err := parseThreshold(q, "successThreshold")
	if err != nil {
		return err
	}
	failureThreshold, err := parseThreshold(q, "failureThreshold")
	if err != nil {
		return err
	}
	period, err := parseSeconds(q, "period", time.Second)
	if err != nil {
		return err
	}
	initialDelay, err := parseSeconds(q, "initialDelay", 0)
	if err != nil {
		return err
	}
	if u.Scheme == "tcp" {
		p.TCPSocket = &TCPSocketAction{Port: port}
	} else {
		p.HTTPGet = &HTTPGetAction{
			Scheme: u.Scheme,
			Port:   port,
			Path:   u.Path,
		}
	}
	p.SuccessThreshold = successThreshold
	p.FailureThreshold = failureThreshold
	p.PeriodSeconds = period
	p.InitialDelaySeconds = initialDelay
	return nil
}

// validate checks the probe's numbers. Zero means the default, so only negative values are rejected.
func (p Probe) validate() error {
	for _, f := range []struct {
		name  string
		value int32
	}{
		{"initialDelaySeconds", p.InitialDelaySeconds},
		{"periodSeconds", p.PeriodSeconds},
		{"successThreshold", p.SuccessThreshold},
		{"failureThreshold", p.FailureThreshold},
	} {
		if f.value < 0 {
			return fmt.Errorf("invalid %s %d: must not be negative", f.name, f.value)
		}
	}
	return nil
}

// parseThreshold parses a threshold in a probe URL. A missing threshold is 0, the default.
func parseThreshold(q url.Values, name string) (int32, error) {
	s := q.Get(name)
	if s == "" {
		return 0, nil
	}
	i, err := strconv.ParseInt(s, 10, 32)
	if err != nil || i < 1 {
		return 0, fmt.Errorf("invalid %s %q: must be a whole number between 1 and %d", name, s, math.MaxInt32)
	}
	return int32(i), nil
}

// parseSeconds parses a duration in a probe URL, and rounds it up to whole seconds.
// A missing duration is 0, the default. A duration below min, or too long for int32 seconds, is an error.
func parseSeconds(q url.Values, name string, min time.Duration) (int32, error) {
	s := q.Get(name)
	if s == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: %w", name, s, err)
	}
	if d < min {
		return 0, fmt.Errorf("invalid %s %q: must be at least %v", name, s, min)
	}
	if d > math.MaxInt32*time.Second {
		return 0, fmt.Errorf("invalid %s %q: must be at most %v", name, s, math.MaxInt32*time.Second)
	}
	return int32((d + time.Second - 1) / time.Second), nil
}

// parsePort parses the port of a URL. An empty port is 0, the default port.
// url.Parse accepts any digits as a port, so a port out of range is an error.
func parsePort(s string) (uint16, error) {
	if s == "" {
		return 0, nil
	}
	port, err := strconv.ParseUint(s, 10, 16)
	if err != nil {
		return 0, fmt.Errorf("invalid port %q", s)
	}
	return uint16(port), nil
}

//lean:may_panic
func (p Probe) URL() *url.URL {
	var u *url.URL
	switch {
	case p.TCPSocket != nil:
		u = p.TCPSocket.URL()
	case p.HTTPGet != nil:
		u = p.HTTPGet.URL()
	default:
		return &url.URL{}
	}
	var x = url.Values{}
	if p.InitialDelaySeconds > 0 {
		x.Add("initialDelay", p.GetInitialDelay().String())
	}
	if p.PeriodSeconds > 0 {
		x.Add("period", p.GetPeriod().String())
	}
	if p.SuccessThreshold > 0 {
		x.Add("successThreshold", fmt.Sprint(p.GetSuccessThreshold()))
	}
	if p.FailureThreshold > 0 {
		x.Add("failureThreshold", fmt.Sprint(p.GetFailureThreshold()))
	}
	u.RawQuery = x.Encode()
	return u
}

func (p Probe) GetInitialDelay() time.Duration {
	if p.InitialDelaySeconds == 0 {
		return p.GetPeriod()
	}
	return time.Duration(p.InitialDelaySeconds) * time.Second
}

// GetPeriod returns the period, which is at least one second, so a probe loop never spins.
//
//lean:ensures result >= time.Second
func (p Probe) GetPeriod() time.Duration {
	if p.PeriodSeconds <= 0 {
		return 5 * time.Second
	}
	return time.Duration(p.PeriodSeconds) * time.Second
}

func (p Probe) GetFailureThreshold() int {
	if p.FailureThreshold == 0 {
		return 20 // 1m
	}
	return int(p.FailureThreshold)
}

func (p Probe) GetSuccessThreshold() int {
	if p.SuccessThreshold == 0 {
		return 1 // 3s
	}
	return int(p.SuccessThreshold)
}
