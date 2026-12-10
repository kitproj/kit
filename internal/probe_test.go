package internal

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kitproj/kit/internal/types"
	"github.com/stretchr/testify/assert"
)

// A negative period or threshold must not make probeLoop spin, or stop it reporting.
func TestProbeLoopNegativePeriodAndThreshold(t *testing.T) {
	l, err := net.Listen("tcp", "localhost:0")
	assert.NoError(t, err)
	defer l.Close()
	var connections atomic.Int64
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			connections.Add(1)
			_ = c.Close()
		}
	}()
	port := uint16(l.Addr().(*net.TCPAddr).Port)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	var successes atomic.Int64
	probe := types.Probe{TCPSocket: &types.TCPSocketAction{Port: port}, InitialDelaySeconds: -1, PeriodSeconds: -1, SuccessThreshold: -1}
	go func() {
		probeLoop(ctx, probe, func(ok bool, err error) {
			if ok {
				successes.Add(1)
			}
		})
	}()
	<-ctx.Done()

	// the period is at least one second, so there is one probe in 500ms
	assert.LessOrEqual(t, connections.Load(), int64(2))
	assert.Equal(t, int64(1), successes.Load())
}
