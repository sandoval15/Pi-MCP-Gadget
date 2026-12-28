// pi-mcp-cli es el programa de la unidad PI-MCP: recibe comandos de la Pi por
// el cable USB, pregunta y los ejecuta en este equipo. Va en un módulo aparte
// porque se compila con Go 1.20, el último que funciona en Windows Server 2012.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/user"
	"time"

	"github.com/gdamore/tcell/v2"

	"pi-mcp-cli/link"
	"pi-mcp-cli/shell"
	"pi-mcp-cli/ui"
)

func main() {
	addr := flag.String("addr", "10.55.0.1:8081", "dirección de la Pi")
	flag.Parse()
	if err := run(*addr); err != nil {
		fmt.Fprintln(os.Stderr, "No se pudo abrir la pantalla:", err)
		os.Exit(1)
	}
}

func describe() link.Host {
	h := link.Host{OS: shell.System(), Arch: shell.Arch(), Shell: shell.Name()}
	h.Hostname, _ = os.Hostname()
	// La carpeta por defecto es la de la persona: en la de la unidad, un
	// comando en marcha impediría expulsarla.
	h.Cwd, _ = os.UserHomeDir()
	if u, err := user.Current(); err == nil {
		h.User = u.Username
	}
	return h
}

func run(addr string) error {
	screen, err := tcell.NewScreen()
	if err != nil {
		return err
	}
	if err := screen.Init(); err != nil {
		return err
	}
	defer screen.Fini()

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	host := describe()
	a := newApp(addr, host.Cwd)
	events := make(chan link.Event)
	go link.Run(ctx, addr, host, events)

	keys, quit := make(chan tcell.Event), make(chan struct{})
	defer close(quit)
	go screen.ChannelEvents(keys, quit)
	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()

	// Sync borra con el color de fondo que acaba de poner Draw; sin él, lo que
	// nunca se dibuja se queda con el de la consola.
	ui.Draw(screen, &a.model, time.Now())
	screen.Sync()
	for {
		select {
		case now := <-ticker.C:
			a.tick(now)
			ui.Draw(screen, &a.model, now)
		case e := <-events:
			a.handle(e)
		case update := <-a.updates:
			update()
		case e := <-keys:
			switch e := e.(type) {
			case *tcell.EventResize:
				screen.Sync()
			case *tcell.EventKey:
				if e.Key() == tcell.KeyEscape || e.Key() == tcell.KeyCtrlC {
					return nil
				}
				a.key(e)
			}
		}
	}
}
