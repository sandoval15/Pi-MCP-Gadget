// Package ui es la pantalla del programa. No sabe de dónde salen los comandos:
// solo dibuja un Model.
package ui

import "time"

type Phase int

const (
	Connecting Phase = iota
	Waiting
	Asking
	Running
)

type Line struct {
	Text string
	Err  bool // salió por stderr
}

type Result struct {
	Note string // si no terminó por sí solo, qué pasó
	Code int
	Took time.Duration
}

type Model struct {
	Phase   Phase
	Address string // dónde se busca a la Pi
	Problem string // por qué no se pudo conectar
	Command string
	Cwd     string // solo si se pidió una carpeta concreta
	Output  []Line
	Result  *Result       // cómo terminó el último comando
	Left    time.Duration // plazo que queda para el comando actual
	Admin   bool
	Auto    bool
	Confirm bool // se pidió el modo automático y falta confirmarlo

	scroll int  // primera línea visible
	pinned bool // la persona se movió: no seguir el final

	mood  Mood
	since time.Time
	quiet time.Time
}

const sleepAfter = 12 * time.Second

// Ask presenta un comando nuevo y despierta a la mascota.
func (m *Model) Ask(command, cwd string, now time.Time) {
	m.Phase = Asking
	m.Command, m.Cwd, m.Output, m.Result = command, cwd, nil, nil
	m.scroll, m.pinned = 0, true
	if m.mood == Asleep {
		m.mood, m.since = Waking, now
	}
}

func (m *Model) Run() { m.Phase, m.pinned = Running, false }

func (m *Model) Finish(r Result) { m.Phase, m.Result, m.pinned = Waiting, &r, false }

func (m *Model) Scroll(lines int) { m.scroll, m.pinned = m.scroll+lines, true }

// Tick avanza el ánimo de la mascota.
func (m *Model) Tick(now time.Time) {
	busy := m.Phase == Asking || m.Phase == Running || m.Confirm
	if busy {
		m.quiet = now
	}
	switch {
	case m.since.IsZero():
		m.since = now
	case m.mood == Waking && now.Sub(m.since) > wakeTime:
		m.mood, m.since = Awake, now
	case m.mood == Awake && now.Sub(m.quiet) > sleepAfter:
		m.mood, m.since = Asleep, now
	}
}
