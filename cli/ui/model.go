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

type Outcome int

const (
	Done Outcome = iota
	Failed
	Rejected
)

type Entry struct {
	Command string
	Outcome Outcome
	Took    time.Duration
	Auto    bool
}

type Model struct {
	Phase   Phase
	Host    string
	User    string
	Admin   bool
	Command string
	Cwd     string
	Left    time.Duration // plazo que queda para el comando actual
	Output  []string
	Auto    bool
	Confirm bool // se pidió el modo automático y falta confirmarlo
	Scroll  int  // primera línea visible del comando
	History []Entry
}
