package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func render(t *testing.T, w, h int, m *Model) string {
	t.Helper()
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(w, h)
	Draw(s, m, 0)
	cells, width, _ := s.GetContents()
	var b strings.Builder
	for i, c := range cells {
		if i > 0 && i%width == 0 {
			b.WriteByte('\n')
		}
		b.WriteString(string(c.Runes))
	}
	return b.String()
}

func TestAskingFitsOldConsole(t *testing.T) {
	m := &Model{Phase: Asking, Host: "PC", User: "yo", Cwd: `C:\`, Command: "dir\x1b[2J \u202eoculto", History: []Entry{{Command: "hostname"}}}
	out := render(t, 80, 25, m)
	t.Log("\n" + out)
	for _, want := range []string{"dir?[2J ?oculto", "Permitir", "Rechazar", "Automático", "√ hostname", "0.0 s", "Esc salir"} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q", want)
		}
	}
}

func TestLongCommandCanBeReadWhole(t *testing.T) {
	m := &Model{Phase: Asking, Command: strings.Repeat("a\n", 20) + "FINAL"}
	if out := render(t, 80, 25, m); !strings.Contains(out, "Faltan") || strings.Contains(out, "FINAL") {
		t.Fatalf("no avisa de que falta comando por ver:\n%s", out)
	}
	m.Scroll = 1000
	if out := render(t, 80, 25, m); !strings.Contains(out, "FINAL") || strings.Contains(out, "Faltan") {
		t.Fatalf("no llega al final:\n%s", out)
	}
}

func TestSmallWindow(t *testing.T) {
	if out := render(t, 40, 10, &Model{}); !strings.Contains(out, "Agranda") {
		t.Fatal(out)
	}
	render(t, 60, 20, &Model{Phase: Running, Confirm: true})
	render(t, 200, 60, &Model{})
}
