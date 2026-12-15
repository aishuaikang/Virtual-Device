package engine

import (
	"fmt"
	"net"
)

// A saved scene can be moved between machines. Check the selected address on
// this machine at startup, without rejecting the scene on import or save.
func checkGPSSource(source string) error {
	if source == "" {
		return nil
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return fmt.Errorf("GPS 本机 IP 不可用: %w", err)
	}
	ip := net.ParseIP(source)
	for _, addr := range addrs {
		if network, ok := addr.(*net.IPNet); ok && network.IP.Equal(ip) {
			return nil
		}
	}
	return fmt.Errorf("GPS 本机 IP 不可用: %s", source)
}
