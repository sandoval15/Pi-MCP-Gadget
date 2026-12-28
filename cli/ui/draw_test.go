package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

var start = time.Unix(1000, 0)

func render(t *testing.T, w, h int, m *Model) string {
	t.Helper()
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(w, h)
	Draw(s, m, start)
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

func has(t *testing.T, out string, want ...string) {
	t.Helper()
	for _, s := range want {
		if !strings.Contains(out, s) {
			t.Errorf("falta %q en:\n%s", s, out)
		}
	}
}

func TestCommandLife(t *testing.T) {
	m := &Model{Phase: Waiting}
	m.Tick(start)
	m.Ask("dir\x1b[2J \u202eoculto", "", start)
	has(t, render(t, 80, 25, m), "> dir?[2J ?oculto", "Permitir", "Rechazar", "Automático")
	m.Run()
	m.Output = []Line{{Text: "uno"}, {Text: "dos", Err: true}}
	has(t, render(t, 80, 25, m), "Ejecutando", "uno", "dos")
	m.Finish(Result{Code: 2, Took: time.Second})
	has(t, render(t, 80, 25, m), "> dir", "dos", "x Terminó con código 2 en 1.0 s")
}

func TestLongCommandCanBeReadWhole(t *testing.T) {
	m := &Model{}
	m.Ask(strings.Repeat("a\n", 20)+"FINAL", "", start)
	if out := render(t, 80, 25, m); !strings.Contains(out, "Faltan") || strings.Contains(out, "FINAL") {
		t.Fatalf("no avisa de que falta comando por ver:\n%s", out)
	}
	m.Scroll(1000)
	if out := render(t, 80, 25, m); !strings.Contains(out, "FINAL") || strings.Contains(out, "Faltan") {
		t.Fatalf("no llega al final:\n%s", out)
	}
	m.Scroll(-1000)
	has(t, render(t, 80, 25, m), "> a", "Faltan")
}

func TestOutputFollowsTheEnd(t *testing.T) {
	m := &Model{}
	m.Ask("x", "", start)
	m.Run()
	for i := 0; i < 50; i++ {
		m.Output = append(m.Output, Line{Text: "línea"})
	}
	m.Output = append(m.Output, Line{Text: "ÚLTIMA"})
	has(t, render(t, 80, 25, m), "> x", "ÚLTIMA")
}

func TestMascotMoods(t *testing.T) {
	m := &Model{Phase: Waiting}
	m.Tick(start)
	expect := func(want Mood) {
		t.Helper()
		if m.mood != want {
			t.Fatalf("ánimo %v, esperaba %v", m.mood, want)
		}
	}
	expect(Asleep)
	now := start.Add(time.Second)
	m.Ask("x", "", now)
	expect(Waking)
	now = now.Add(wakeTime + time.Millisecond)
	m.Tick(now)
	expect(Awake)
	now = now.Add(time.Minute)
	m.Tick(now) // sigue el comando en pantalla: no se duerme
	expect(Awake)
	m.Finish(Result{})
	m.Tick(now.Add(time.Second))
	expect(Awake)
	m.Tick(now.Add(sleepAfter + time.Second))
	expect(Asleep)
}

func TestSpriteShape(t *testing.T) {
	for i, row := range mascot {
		if len(row) != mascotWidth {
			t.Errorf("fila %d: %d columnas", i, len(row))
		}
	}
	for i := 0; i <= 100; i++ {
		if lift, _ := hop(float64(i) / 100); lift < 0 || lift > headroom {
			t.Errorf("salto %d: %d", i, lift)
		}
	}
}

func TestWindowSizes(t *testing.T) {
	has(t, render(t, 40, 10, &Model{}), "Agranda")
	render(t, 60, 22, &Model{Phase: Running, Confirm: true, Admin: true})
	render(t, 200, 60, &Model{})
}
