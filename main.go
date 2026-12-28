package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"pi-mcp-gadget/backend"
	"pi-mcp-gadget/config"
	"pi-mcp-gadget/mcp"
	"pi-mcp-gadget/tools"
)

const version = "0.3.0"

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "dirección de escucha (solo localhost)")
	tokenFile := flag.String("token-file", "/etc/pi-mcp/token", "fichero con el token de acceso")
	socket := flag.String("backend", "/run/pi-backend/mcp.sock", "socket de pi-backend")
	flag.Parse()

	if err := run(*addr, *tokenFile, *socket); err != nil {
		log.Fatal(err)
	}
}

func run(addr, tokenFile, socket string) error {
	if err := config.CheckLoopback(addr); err != nil {
		return err
	}
	token, err := config.LoadToken(tokenFile)
	if err != nil {
		return err
	}

	server := mcp.NewServer("pi-mcp", version)
	server.AddTool(tools.Status())
	pc := backend.NewClient(socket)
	server.AddTool(tools.PCStatus(pc))
	server.AddTool(tools.Exec(pc))
	server.AddTool(tools.PowerOff(pc, tools.Logind))
	server.AddTool(tools.Reboot(pc, tools.Logind))

	mux := http.NewServeMux()
	mux.Handle("/mcp", mcp.NewHandler(server, token))

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	log.Printf("pi-mcp %s en http://%s/mcp", version, addr)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}
