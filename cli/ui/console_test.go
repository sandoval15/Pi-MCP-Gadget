package ui

import (
	"os"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// Solo a mano, dentro de una consola real: MEDIR=fichero.
func TestConsoleSpeed(t *testing.T) {
	path := os.Getenv("MEDIR")
	if path == "" {
		t.Skip("necesita una consola real")
	}
	s, err := tcell.NewScreen()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	m := &Model{Phase: Waiting}
	at := time.Now()
	Draw(s, m, at)
	first := time.Since(at)
	at = time.Now()
	s.Sync()
	sync := time.Since(at)
	m.Ask("x", "", time.Now())
	at = time.Now()
	for i := 0; i < 30; i++ {
		m.Tick(time.Now())
		Draw(s, m, at.Add(time.Duration(i)*40*time.Millisecond))
	}
	frame := time.Since(at) / 30
	s.Fini()
	os.WriteFile(path, []byte("primero "+first.String()+", completo "+sync.String()+", cuadro "+frame.String()+"\n"), 0o644)
}
