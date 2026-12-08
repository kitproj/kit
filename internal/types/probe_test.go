package types

import (
	"testing"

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
