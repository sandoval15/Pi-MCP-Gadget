package main

import (
	"time"
	"unicode"

	"github.com/gdamore/tcell/v2"

	"pi-mcp-cli/ui"
)

type sample struct {
	command string
	output  []string
	outcome ui.Outcome
}

var samples = []sample{
	{"hostname", []string{"MI-EQUIPO"}, ui.Done},
	{`Get-ChildItem C:\Proyectos | Sort-Object LastWriteTime`, []string{"Mode    LastWriteTime      Name", "d----   27/12/2026 21:04   web", "d----   27/12/2026 22:08   pi-mcp-gadget", "-a---   27/12/2026 22:31   notas.txt"}, ui.Done},
	{"ping servidor-que-no-existe", []string{"La solicitud de ping no pudo encontrar el host."}, ui.Failed},
	{"$inicio = (Get-Date).AddDays(-7)\nforeach ($registro in 'System', 'Application') {\n  Get-WinEvent -FilterHashtable @{\n    LogName = $registro\n    Level = 1, 2\n    StartTime = $inicio\n  } | Group-Object ProviderName\n}", []string{"Count Name", "   12 Service Control Manager", "    3 disk"}, ui.Done},
}

// demo imita a la Pi: manda los comandos de ejemplo uno tras otro.
type demo struct {
	model ui.Model
	next  int
	since time.Time // cuándo empezó la fase actual
}

const deadline = 60 * time.Second

func newDemo() *demo {
	return &demo{since: time.Now(), model: ui.Model{Host: "MI-EQUIPO", User: "usuario", Cwd: `C:\Users\usuario`}}
}

func (d *demo) enter(p ui.Phase) {
	d.model.Phase, d.since = p, time.Now()
}

func (d *demo) tick(now time.Time) {
	m, spent := &d.model, now.Sub(d.since)
	current := samples[d.next%len(samples)]
	m.Left = deadline - spent
	switch m.Phase {
	case ui.Connecting:
		if spent > 3*time.Second {
			d.enter(ui.Waiting)
		}
	case ui.Waiting:
		if spent > 3*time.Second && !m.Confirm {
			m.Command, m.Scroll = current.command, 0
			if m.Auto {
				d.enter(ui.Running)
			} else {
				d.enter(ui.Asking)
			}
		}
	case ui.Asking:
		if m.Left <= 0 {
			d.finish(ui.Rejected, 0)
		}
	case ui.Running:
		shown := int(spent / (700 * time.Millisecond))
		if shown > len(current.output) {
			d.finish(current.outcome, spent)
			return
		}
		m.Output = current.output[:shown]
	}
}

func (d *demo) finish(o ui.Outcome, took time.Duration) {
	m := &d.model
	m.History = append(m.History, ui.Entry{Command: m.Command, Outcome: o, Took: took, Auto: m.Auto && o != ui.Rejected})
	m.Output = nil
	d.next++
	d.enter(ui.Waiting)
}

func (d *demo) key(e *tcell.EventKey) {
	m := &d.model
	switch e.Key() {
	case tcell.KeyUp:
		m.Scroll--
		return
	case tcell.KeyDown:
		m.Scroll++
		return
	}
	key := unicode.ToLower(e.Rune())
	if m.Confirm {
		switch key {
		case 's':
			m.Auto = true
			if m.Phase == ui.Asking {
				d.enter(ui.Running)
			}
			m.Confirm = false
		case 'n':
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
		d.enter(ui.Running)
	case key == 'n' && m.Phase == ui.Asking:
		d.finish(ui.Rejected, 0)
	}
}
