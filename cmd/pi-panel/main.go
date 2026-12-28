// pi-panel sirve la página web de la Pi. Va aparte de pi-mcp para que el
// servidor MCP no tenga permiso para cambiar la red.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"pi-mcp-gadget/panel"
	"pi-mcp-gadget/wifi"
)

func main() {
	addr := flag.String("addr", "10.55.0.1:80", "dirección de escucha")
	device := flag.String("device", "usb0", "única interfaz que atiende; vacío para no limitar")
	iface := flag.String("wifi", "wlan0", "interfaz WiFi que se configura")
	password := flag.String("password-file", "/var/lib/pi-panel/password", "fichero de la contraseña de la página")
	check := flag.Bool("check", false, "guarda y borra una red ficticia para comprobar los permisos, y termina")
	flag.Parse()

	manager := wifi.NewManager(wifi.Nmcli, *iface)
	var err error
	if *check {
		err = checkPermissions(manager)
	} else {
		err = serve(*addr, *device, *password, manager)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func checkPermissions(m *wifi.Manager) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	const ssid = "pi-panel: prueba"
	if _, err := m.Scan(ctx, true); err != nil {
		return detail("buscar redes", err)
	}
	if err := m.Save(ctx, wifi.Request{SSID: ssid, Password: "clave de prueba"}); err != nil {
		return detail("guardar una red", err)
	}
	profiles, err := m.Profiles(ctx)
	if err != nil {
		return detail("leer las redes", err)
	}
	for _, p := range profiles {
		if p.SSID == ssid {
			if err := m.Forget(ctx, p.UUID); err != nil {
				return detail("borrar una red", err)
			}
			fmt.Println("Permisos de red correctos")
			return nil
		}
	}
	return errors.New("la red de prueba no aparece entre las guardadas")
}

func detail(step string, err error) error {
	var exit *wifi.ExitError
	if errors.As(err, &exit) {
		return fmt.Errorf("%s: %w: %s", step, err, strings.TrimSpace(exit.Output))
	}
	return fmt.Errorf("%s: %w", step, err)
}

func serve(addr, device, password string, manager *wifi.Manager) error {
	handler, err := panel.New(strings.TrimSuffix(addr, ":80"), password, manager)
	if err != nil {
		return err
	}
	config := net.ListenConfig{Control: bindToDevice(device)}
	listener, err := config.Listen(context.Background(), "tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(listener) }()
	log.Printf("pi-panel en http://%s", addr)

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
