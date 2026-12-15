package main

import (
	"net/netip"
	"testing"
)

func TestGetLocalIPsOnlyReturnsNonLoopbackIPv4(t *testing.T) {
	// An offline machine can legitimately have no non-loopback interface.
	for _, address := range NewApp().GetLocalIPs() {
		ip, err := netip.ParseAddr(address)
		if err != nil || !ip.Is4() || ip.IsLoopback() {
			t.Errorf("unexpected local address %q", address)
		}
	}
}
