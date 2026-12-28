// Package usbnet abre puertos que solo atienden por el cable USB.
package usbnet

import (
	"context"
	"net"
)

// Listen escucha en addr solo a través de device; vacío para no limitar.
func Listen(addr, device string) (net.Listener, error) {
	config := net.ListenConfig{Control: bindToDevice(device)}
	return config.Listen(context.Background(), "tcp", addr)
}
