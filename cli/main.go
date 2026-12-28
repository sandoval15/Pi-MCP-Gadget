// pi-mcp-cli es el programa de la unidad PI-MCP. Va en un módulo aparte porque
// se compila con Go 1.20, el último que funciona en Windows Server 2012.
//
// De momento es una muestra de la pantalla con datos de ejemplo: no se conecta
// a la Pi ni ejecuta nada.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/gdamore/tcell/v2"

	"pi-mcp-cli/ui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "No se pudo abrir la pantalla:", err)
		os.Exit(1)
	}
}

func run() error {
	screen, err := tcell.NewScreen()
	if err != nil {
		return err
	}
	if err := screen.Init(); err != nil {
		return err
	}
	defer screen.Fini()

	events, quit := make(chan tcell.Event), make(chan struct{})
	defer close(quit)
	go screen.ChannelEvents(events, quit)
	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()

	start := time.Now()
	d := newDemo()
	for {
		ui.Draw(screen, &d.model, time.Since(start))
		select {
		case <-ticker.C:
			d.tick(time.Now())
		case e := <-events:
			switch e := e.(type) {
			case *tcell.EventResize:
				screen.Sync()
			case *tcell.EventKey:
				if e.Key() == tcell.KeyEscape || e.Key() == tcell.KeyCtrlC {
					return nil
				}
				d.key(e)
			}
		}
	}
}
