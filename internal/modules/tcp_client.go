package modules

import (
	"context"
	"sync"
	"time"
)

const clientReconnectInterval = 5 * time.Second

// runTCPClient owns the reconnect loop and all workers started by its dial
// attempts. Stop cancels ctx and closes sockets before the engine joins Start.
func runTCPClient(ctx context.Context, connect func(*sync.WaitGroup), cleanupInactive func()) {
	if ctx.Err() != nil {
		return
	}
	var workers sync.WaitGroup
	defer workers.Wait()
	if cleanupInactive != nil {
		workers.Go(cleanupInactive)
	}
	connect(&workers)

	ticker := time.NewTicker(clientReconnectInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			connect(&workers)
		}
	}
}
