// pi-backend lleva los comandos del servidor MCP a la computadora conectada por
// USB. Va aparte de pi-mcp para que el proceso expuesto a internet no abra
// también puertos hacia la computadora.
package main

import (
	"context"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"pi-mcp-gadget/backend"
	"pi-mcp-gadget/usbnet"
)

func main() {
	addr := flag.String("addr", "10.55.0.1:8081", "dirección para la computadora")
	device := flag.String("device", "usb0", "única interfaz que atiende; vacío para no limitar")
	socket := flag.String("socket", "/run/pi-backend/mcp.sock", "socket para el servidor MCP")
	flag.Parse()

	if err := run(*addr, *device, *socket); err != nil {
		log.Fatal(err)
	}
}

func run(addr, device, socket string) error {
	usb, err := usbnet.Listen(addr, device)
	if err != nil {
		return err
	}
	defer usb.Close()
	if err := os.Remove(socket); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	local, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	defer local.Close()
	if err := os.Chmod(socket, 0o660); err != nil {
		return err
	}

	hub := backend.NewHub()
	servers := []*http.Server{newServer(backend.USB(hub, addr)), newServer(backend.Local(hub))}
	failed := make(chan error, 2)
	go func() { failed <- servers[0].Serve(usb) }()
	go func() { failed <- servers[1].Serve(local) }()
	log.Printf("pi-backend en http://%s y %s", addr, socket)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	// La sesión de la computadora no termina sola: no hay nada que esperar.
	for _, s := range servers {
		s.Close()
	}
	return nil
}

func newServer(h http.Handler) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
	}
}
