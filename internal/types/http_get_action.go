package types

import (
	"fmt"
	"net/url"
	"strings"
)

// HTTPGetAction describes an action based on HTTP Locks requests.
type HTTPGetAction struct {
	// Scheme to use for connecting to the host. Defaults to HTTP.
	Scheme string `json:"scheme,omitempty"`
	// Number of the port
	Port uint16 `json:"port,omitempty"`
	// Path to access on the HTTP server.
	Path string `json:"path,omitempty"`
}

//lean:may_panic
func (a HTTPGetAction) URL() *url.URL {
	return &url.URL{Scheme: a.GetProto(), Host: fmt.Sprintf("localhost:%v", a.Port), Path: a.Path}
}

//lean:requires a != nil
func (a *HTTPGetAction) Unstring(s string) error {
	x, err := url.Parse(s)
	if err != nil {
		return err
	}
	a.Scheme = x.Scheme
	port, err := parsePort(x.Port())
	if err != nil {
		return err
	}
	a.Port = port
	a.Path = x.Path
	return nil
}

//lean:may_panic
func (a HTTPGetAction) GetProto() string {
	if a.Scheme == "" {
		return "http"
	}
	return strings.ToLower(a.Scheme)
}

//lean:may_panic
func (a HTTPGetAction) GetURL() string {
	// url.URL adds the "/" between the host and a path that does not start with one.
	u := url.URL{Scheme: a.GetProto(), Host: fmt.Sprintf("localhost:%v", a.GetPort()), Path: a.Path}
	return u.String()
}

//lean:may_panic
func (a HTTPGetAction) GetPort() uint16 {
	if a.Port > 0 {
		return a.Port
	}
	if a.GetProto() == "https" {
		return 443
	}
	return 80
}
