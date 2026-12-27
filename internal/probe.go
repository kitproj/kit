package internal

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/kitproj/kit/internal/types"
)

func probeLoop(ctx context.Context, probe types.Probe, callback func(ok bool, err error)) {

	initialDelay := probe.GetInitialDelay()
	// GetPeriod is at least one second, so the loop never spins.
	period := probe.GetPeriod()
	// A threshold below 1 would never be reached, so treat it as 1.
	successThreshold := max(1, probe.GetSuccessThreshold())
	failureThreshold := max(1, probe.GetFailureThreshold())
	time.Sleep(initialDelay)
	successes, failures := 0, 0
	for {
		select {
		case <-ctx.Done():
			return
		default:
			var err error
			if tcp := probe.TCPSocket; tcp != nil {
				_, err = net.Dial("tcp", fmt.Sprintf("localhost:%v", tcp.Port))
			} else if httpGet := probe.HTTPGet; httpGet != nil {
				err = func() error {
					resp, err := http.Get(httpGet.GetURL())
					if err != nil {
						return fmt.Errorf("failed to get %q: %w", httpGet.GetURL(), err)
					}
					defer resp.Body.Close()
					if resp.StatusCode >= 300 {
						data, _ := io.ReadAll(resp.Body)
						return fmt.Errorf("%s: %q", resp.Status, data)
					}
					return nil
				}()
			} else {
				panic(fmt.Errorf("probe not supported"))
			}

			// the process stopped during the probe, so the result says nothing
			if ctx.Err() != nil {
				return
			}

			if err == nil {
				failures = 0
				successes++
			} else {
				successes = 0
				failures++
			}

			if successes == successThreshold {
				callback(true, nil)
			} else if failures == failureThreshold {
				callback(false, err)
			}
			time.Sleep(period)
		}
	}
}
