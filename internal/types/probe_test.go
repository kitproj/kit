package types

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestProbe_String(t *testing.T) {
	p := Probe{
		TCPSocket: &TCPSocketAction{
			Port: 8080,
		},
		InitialDelaySeconds: 1,
	}

	assert.Equal(t, "tcp://localhost:8080?initialDelay=1s", p.String())
}

func TestProbe_Unstring(t *testing.T) {
	t.Run("HTTP", func(t *testing.T) {
		p := Probe{}
		assert.NoError(t, p.Unstring("http://localhost:8080/healthz"))
		assert.Equal(t, uint16(8080), p.HTTPGet.Port)
		assert.Equal(t, "/healthz", p.HTTPGet.Path)
	})
	t.Run("NoPort", func(t *testing.T) {
		p := Probe{}
		assert.NoError(t, p.Unstring("http://localhost/healthz"))
		assert.Equal(t, uint16(0), p.HTTPGet.Port)
	})
	t.Run("PortOutOfRange", func(t *testing.T) {
		p := Probe{}
		assert.EqualError(t, p.Unstring("http://localhost:99999/healthz"), `invalid port "99999"`)
		assert.Nil(t, p.HTTPGet)
	})
	t.Run("TCPPortOutOfRange", func(t *testing.T) {
		p := Probe{}
		assert.EqualError(t, p.Unstring("tcp://localhost:65536"), `invalid port "65536"`)
		assert.Nil(t, p.TCPSocket)
	})
}

func TestHTTPGetAction_Unstring(t *testing.T) {
	a := HTTPGetAction{}
	assert.NoError(t, a.Unstring("https://localhost:8443/healthz"))
	assert.Equal(t, HTTPGetAction{Scheme: "https", Port: 8443, Path: "/healthz"}, a)
	assert.EqualError(t, a.Unstring("http://localhost:99999/healthz"), `invalid port "99999"`)
}

func TestProbe_UnstringTimings(t *testing.T) {
	for _, tt := range []struct {
		in           string
		period       int32
		initialDelay int32
	}{
		{"tcp://localhost:8080?period=1s", 1, 0},
		// a fraction of a second is rounded up
		{"tcp://localhost:8080?period=1.1s", 2, 0},
		{"tcp://localhost:8080?initialDelay=500ms", 0, 1},
		{"tcp://localhost:8080?initialDelay=0s", 0, 0},
		{"tcp://localhost:8080?period=2147483647s&initialDelay=2147483647s", 2147483647, 2147483647},
	} {
		t.Run(tt.in, func(t *testing.T) {
			p := Probe{}
			assert.NoError(t, p.Unstring(tt.in))
			assert.Equal(t, tt.period, p.PeriodSeconds)
			assert.Equal(t, tt.initialDelay, p.InitialDelaySeconds)
		})
	}
	t.Run("Thresholds", func(t *testing.T) {
		p := Probe{}
		assert.NoError(t, p.Unstring("tcp://localhost:8080?successThreshold=2&failureThreshold=3"))
		assert.Equal(t, 2, p.GetSuccessThreshold())
		assert.Equal(t, 3, p.GetFailureThreshold())
	})
	for _, tt := range []struct {
		in  string
		err string
	}{
		{"tcp://localhost:8080?period=500ms", `invalid period "500ms": must be at least 1s`},
		{"tcp://localhost:8080?period=0s", `invalid period "0s": must be at least 1s`},
		{"tcp://localhost:8080?period=-1s", `invalid period "-1s": must be at least 1s`},
		{"tcp://localhost:8080?period=1000000h", `invalid period "1000000h": must be at most 596523h14m7s`},
		{"tcp://localhost:8080?period=soon", `invalid period "soon": time: invalid duration "soon"`},
		{"tcp://localhost:8080?initialDelay=-1s", `invalid initialDelay "-1s": must be at least 0s`},
		{"tcp://localhost:8080?initialDelay=1000000h", `invalid initialDelay "1000000h": must be at most 596523h14m7s`},
		{"tcp://localhost:8080?successThreshold=-1", `invalid successThreshold "-1": must be a whole number between 1 and 2147483647`},
		{"tcp://localhost:8080?successThreshold=0", `invalid successThreshold "0": must be a whole number between 1 and 2147483647`},
		{"tcp://localhost:8080?failureThreshold=-3", `invalid failureThreshold "-3": must be a whole number between 1 and 2147483647`},
		{"tcp://localhost:8080?failureThreshold=2147483648", `invalid failureThreshold "2147483648": must be a whole number between 1 and 2147483647`},
	} {
		t.Run(tt.in, func(t *testing.T) {
			p := Probe{}
			assert.EqualError(t, p.Unstring(tt.in), tt.err)
			assert.Equal(t, Probe{}, p)
		})
	}
}

func TestProbe_UnmarshalJSON(t *testing.T) {
	t.Run("Valid", func(t *testing.T) {
		var p Probe
		assert.NoError(t, json.Unmarshal([]byte(`{"tcpSocket":{"port":8080},"periodSeconds":2,"initialDelaySeconds":3,"successThreshold":4,"failureThreshold":5}`), &p))
		assert.Equal(t, Probe{TCPSocket: &TCPSocketAction{Port: 8080}, PeriodSeconds: 2, InitialDelaySeconds: 3, SuccessThreshold: 4, FailureThreshold: 5}, p)
	})
	for _, field := range []string{"initialDelaySeconds", "periodSeconds", "successThreshold", "failureThreshold"} {
		t.Run(field, func(t *testing.T) {
			var p Probe
			err := json.Unmarshal([]byte(`{"tcpSocket":{"port":8080},"`+field+`":-1}`), &p)
			assert.EqualError(t, err, "invalid "+field+" -1: must not be negative")
		})
		t.Run(field+"Overflow", func(t *testing.T) {
			var p Probe
			err := json.Unmarshal([]byte(`{"tcpSocket":{"port":8080},"`+field+`":2147483648}`), &p)
			assert.Error(t, err)
		})
	}
	t.Run("URL", func(t *testing.T) {
		var p Probe
		assert.EqualError(t, json.Unmarshal([]byte(`"tcp://localhost:8080?period=-5s"`), &p), `invalid period "-5s": must be at least 1s`)
	})
}

func TestProbe_GetPeriodIsPositive(t *testing.T) {
	assert.Equal(t, 5*time.Second, Probe{PeriodSeconds: -1}.GetPeriod())
	assert.Equal(t, 5*time.Second, Probe{}.GetPeriod())
	assert.Equal(t, time.Second, Probe{PeriodSeconds: 1}.GetPeriod())
}
