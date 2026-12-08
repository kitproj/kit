package types

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHTTPGetAction_URL(t *testing.T) {
	a := HTTPGetAction{
		Scheme: "https",
		Port:   8080,
	}
	assert.Equal(t, "https://localhost:8080", a.URL().String())
}

func TestHTTPGetAction_GetURL(t *testing.T) {
	assert.Equal(t, "http://localhost:80", HTTPGetAction{}.GetURL())
	assert.Equal(t, "http://localhost:80/healthz", HTTPGetAction{Path: "/healthz"}.GetURL())
	assert.Equal(t, "http://localhost:80/healthz", HTTPGetAction{Path: "healthz"}.GetURL())
	assert.Equal(t, "https://localhost:8443/healthz", HTTPGetAction{Scheme: "HTTPS", Port: 8443, Path: "healthz"}.GetURL())
}
