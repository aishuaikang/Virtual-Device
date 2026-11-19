package modules

import (
	"context"
	"time"
	"virtual-device-ui/internal/config"
)

func rebootOfflineDuration(seconds uint32) time.Duration {
	if seconds == 0 {
		seconds = config.DefaultRebootOfflineSeconds
	}
	return time.Duration(seconds) * time.Second
}

func waitForReboot(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return ctx.Err() == nil
	}
}
