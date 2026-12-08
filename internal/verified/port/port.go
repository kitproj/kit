// Package port holds pure port logic that is formally verified with go2lean.
//
// Keep this package small and free of imports: go2lean translates every function in it to Lean,
// and the contracts (the //lean: comments) are proved by `go tool go2lean check ./internal/verified/port`.
package port

// HostPort returns the host port that a container port is routed to.
// A host port of 0 means "not set", so the container port is used.
//
//lean:ensures hostPort != 0 ==> result == hostPort
//lean:ensures hostPort == 0 ==> result == containerPort
//lean:ensures containerPort != 0 ==> result != 0
func HostPort(containerPort, hostPort uint16) uint16 {
	if hostPort == 0 {
		return containerPort
	}
	return hostPort
}
