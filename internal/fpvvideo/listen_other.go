//go:build !darwin

package fpvvideo

import "net"

func listenRTSP(network, address string) (net.Listener, error) {
	return net.Listen(network, address)
}
