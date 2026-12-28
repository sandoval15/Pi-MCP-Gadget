package main

import (
	"time"
	"unicode"

	"github.com/gdamore/tcell/v2"

	"pi-mcp-cli/ui"
)

type sample struct {
	command string
	output  []ui.Line
	code    int
}

var samples = []sample{
	{"hostname", []ui.Line{{Text: "MI-EQUIPO"}}, 0},
	{`Get-ChildItem C:\Proyectos | Sort-Object LastWriteTime`, []ui.Line{{Text: "Mode    LastWriteTime      Name"}, {Text: "d----   27/12/2026 21:04   web"}, {Text: "d----   27/12/2026 22:08   pi-mcp-gadget"}, {Text: "-a---   27/12/2026 22:31   notas.txt"}}, 0},
	{"ping servidor-que-no-existe", []ui.Line{{Text: "La solicitud de ping no pudo encontrar el host.", Err: true}}, 1},
	{"$inicio = (Get-Date).AddDays(-7)\nforeach ($registro in 'System', 'Application') {\n  Get-WinEvent -FilterHashtable @{\n    LogName = $registro\n    Level = 1, 2\n    StartTime = $inicio\n  } |\n    Group-Object ProviderName |\n    Sort-Object Count -Descending |\n    Select-Object -First 5 Count, Name\n}", []ui.Line{{Text: "Count Name"}, {Text: "   12 Service Control Manager"}, {Text: "    3 disk"}}, 0},
}

// demo imita a la Pi: manda los comandos de ejemplo uno tras otro.
type demo struct {
	model ui.Model
	next  int
	since time.Time // cuándo empezó la fase actual
	pause time.Duration
}

const deadline = 60 * time.Second

func newDemo() *demo {
	return &demo{since: time.Now(), pause: 5 * time.Second}
}

func (d *demo) tick(now time.Time) {
	m, spent := &d.model, now.Sub(d.since)
	current := samples[d.next%len(samples)]
	m.Left = deadline - spent
	switch m.Phase {
	case ui.Connecting:
		if spent > 3*time.Second {
			m.Phase, d.since = ui.Waiting, now
		}
	case ui.Waiting:
		if spent > d.pause && !m.Confirm {
			d.since = now
			m.Ask(current.command, "", now)
			if m.Auto {
				m.Run()
			}
		}
	case ui.Asking:
		if m.Left <= 0 {
			d.finish(ui.Result{Rejected: true})
		}
	case ui.Running:
		shown := int(spent / (500 * time.Millisecond))
		if shown > len(current.output) {
			d.finish(ui.Result{Code: current.code, Took: spent})
			break
		}
		m.Output = current.output[:shown]
	}
	m.Tick(now)
}

func (d *demo) run() {
	d.model.Run()
	d.since = time.Now()
}

// Cada dos comandos la pausa es larga, para ver a la mascota dormirse.
func (d *demo) finish(r ui.Result) {
	d.model.Finish(r)
	d.next++
	d.since, d.pause = time.Now(), 5*time.Second
	if d.next%2 == 0 {
		d.pause = 20 * time.Second
	}
}

func (d *demo) key(e *tcell.EventKey) {
	m := &d.model
	switch e.Key() {
	case tcell.KeyUp:
		m.Scroll(-1)
		return
	case tcell.KeyDown:
		m.Scroll(1)
		return
	}
	key := unicode.ToLower(e.Rune())
	if m.Confirm {
		if key == 's' {
			m.Auto = true
			if m.Phase == ui.Asking {
				d.run()
			}
		}
		if key == 's' || key == 'n' {
			m.Confirm = false
		}
		return
	}
	switch {
	case key == 'a' && m.Auto:
		m.Auto = false
	case key == 'a' && m.Phase != ui.Connecting:
		m.Confirm = true
	case key == 's' && m.Phase == ui.Asking:
		d.run()
	case key == 'n' && m.Phase == ui.Asking:
		d.finish(ui.Result{Rejected: true})
	}
}
