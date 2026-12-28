package main

import (
	"bytes"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/gdamore/tcell/v2"

	"pi-mcp-cli/link"
	"pi-mcp-cli/shell"
	"pi-mcp-cli/ui"
)

const (
	maxLines = 1000

	// Una S pulsada de más no debe aprobar el comando siguiente sin leerlo.
	readTime = 700 * time.Millisecond
)

// app une la conexión con la pantalla. Todo se toca desde un solo hilo, el del
// bucle de main; los demás le hablan por updates.
type app struct {
	model   ui.Model
	home    string
	updates chan func()

	queue   []*link.Request // esperan turno: se enseñan de uno en uno
	current *link.Request
	asked   time.Time
	started time.Time
}

func newApp(address, home string) *app {
	return &app{
		home:    home,
		updates: make(chan func(), 64),
		model:   ui.Model{Address: address, Admin: shell.Admin()},
	}
}

func (a *app) handle(e link.Event) {
	m := &a.model
	switch e.Kind {
	case link.Connected:
		m.Phase, m.Problem = ui.Waiting, ""
	case link.Lost:
		if a.current != nil {
			m.Finish(ui.Result{Note: "Se perdió la conexión con la Pi: comando cancelado"})
		}
		a.current, a.queue = nil, nil
		m.Phase, m.Problem, m.Confirm = ui.Connecting, e.Err.Error(), false
	case link.Asked:
		a.queue = append(a.queue, e.Request)
		a.next()
	case link.Cancelled:
		a.cancelled(e.Request)
	}
}

// next pone en pantalla el siguiente comando, si no hay otro.
func (a *app) next() {
	if a.current != nil || len(a.queue) == 0 {
		return
	}
	a.current, a.queue = a.queue[0], a.queue[1:]
	a.asked = time.Now()
	a.model.Ask(a.current.Command, a.current.Cwd, a.asked)
	if a.model.Auto && !a.model.Confirm {
		a.run()
	}
}

func (a *app) cancelled(r *link.Request) {
	reason := "Nadie aprobó el comando a tiempo. No se ejecutó."
	for i, waiting := range a.queue {
		if waiting == r {
			a.queue = append(a.queue[:i:i], a.queue[i+1:]...)
			go r.Refuse(reason)
			return
		}
	}
	// Si ya estaba en marcha, execute se entera por el contexto y lo cierra.
	if r == a.current && a.model.Phase == ui.Asking {
		go r.Refuse(reason)
		a.finish(ui.Result{Note: "Se acabó el plazo: no se ejecutó"})
	}
}

func (a *app) finish(r ui.Result) {
	a.model.Finish(r)
	a.current = nil
	a.next()
}

func (a *app) refuse() {
	go a.current.Refuse("La persona rechazó el comando. No se ejecutó.")
	a.finish(ui.Result{Note: "Rechazado: no se ejecutó"})
}

func (a *app) run() {
	a.model.Run()
	a.started = time.Now()
	go a.execute(a.current)
}

// execute corre en su propio hilo mientras dura el comando.
func (a *app) execute(r *link.Request) {
	cwd := r.Cwd
	if cwd == "" {
		cwd = a.home
	}
	stdout := &stream{a: a, r: r, name: "stdout"}
	stderr := &stream{a: a, r: r, name: "stderr"}
	code, err := shell.Run(r.Context, r.Command, cwd, stdout, stderr)
	stdout.flush()
	stderr.flush()

	result := ui.Result{Code: code}
	switch {
	case err != nil:
		result.Note = "No se pudo iniciar: " + err.Error()
		r.Refuse("No se pudo iniciar el comando: " + err.Error())
	default:
		if r.Context.Err() != nil {
			result.Note = "Cancelado: se acabó el plazo o se cortó la petición"
		}
		r.Exit(code)
	}
	a.updates <- func() {
		if a.current == r {
			result.Took = time.Since(a.started)
			a.finish(result)
		}
	}
}

// stream manda la salida a la Pi tal cual y a la pantalla por líneas.
type stream struct {
	a    *app
	r    *link.Request
	name string

	mu   sync.Mutex
	rest []byte
}

func (s *stream) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.r.Output(s.name, p); err != nil {
		return 0, err
	}
	s.rest = append(s.rest, p...)
	if i := bytes.LastIndexByte(s.rest, '\n'); i >= 0 {
		s.show(s.rest[:i])
		s.rest = append([]byte(nil), s.rest[i+1:]...)
	}
	return len(p), nil
}

func (s *stream) flush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.rest) > 0 {
		s.show(s.rest)
		s.rest = nil
	}
}

func (s *stream) show(p []byte) {
	texts := strings.Split(strings.ToValidUTF8(string(p), "?"), "\n")
	if extra := len(texts) - maxLines; extra > 0 {
		texts = texts[extra:]
	}
	lines := make([]ui.Line, len(texts))
	for i, text := range texts {
		text = strings.TrimSuffix(text, "\r")
		// Una barra de progreso reescribe su línea: solo vale la última versión.
		text = text[strings.LastIndexByte(text, '\r')+1:]
		lines[i] = ui.Line{Text: text, Err: s.name == "stderr"}
	}
	s.a.updates <- func() {
		if s.a.current != s.r {
			return
		}
		out := append(s.a.model.Output, lines...)
		if extra := len(out) - maxLines; extra > 0 {
			out = append([]ui.Line(nil), out[extra:]...)
		}
		s.a.model.Output = out
	}
}

func (a *app) tick(now time.Time) {
	if a.current != nil {
		if a.model.Left = a.current.Deadline.Sub(now); a.model.Left < 0 {
			a.model.Left = 0
		}
	}
	a.model.Tick(now)
}

func (a *app) key(e *tcell.EventKey) {
	m := &a.model
	switch e.Key() {
	case tcell.KeyUp:
		m.Scroll(-1)
		return
	case tcell.KeyDown:
		m.Scroll(1)
		return
	case tcell.KeyPgUp:
		m.Scroll(-8)
		return
	case tcell.KeyPgDn:
		m.Scroll(8)
		return
	}
	key := unicode.ToLower(e.Rune())
	if m.Confirm {
		if key == 's' {
			m.Auto = true
			if m.Phase == ui.Asking {
				a.run()
			}
		}
		if key == 's' || key == 'n' {
			m.Confirm = false
		}
		return
	}
	asking := m.Phase == ui.Asking && time.Since(a.asked) >= readTime
	switch {
	case key == 'a' && m.Auto:
		m.Auto = false
	case key == 'a' && m.Phase != ui.Connecting:
		m.Confirm = true
	case key == 's' && asking:
		a.run()
	case key == 'n' && asking:
		a.refuse()
	}
}
