package backend

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
)

const (
	maxRunning  = 4
	cancelGrace = 3 * time.Second
	silence     = 3 * PingEvery
)

// Hub empareja cada comando con la respuesta de la computadora conectada.
type Hub struct {
	mu      sync.Mutex
	session *session
}

type session struct {
	id       string
	host     Host
	events   chan Event
	closed   chan struct{}
	lastSeen time.Time
	running  map[string]*running
}

type running struct {
	stdout, stderr output
	exit           Exit
	done           chan struct{}
}

func NewHub() *Hub { return &Hub{} }

// Host devuelve la computadora conectada, o nil.
func (h *Hub) Host() *Host {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.session == nil {
		return nil
	}
	host := h.session.host
	return &host
}

// Run manda un comando a la computadora y espera a que termine, a que venza el
// plazo o a que quien lo pidió se marche.
func (h *Hub) Run(ctx context.Context, cmd Command) (*Result, error) {
	if strings.TrimSpace(cmd.Command) == "" {
		return nil, Error("Falta el comando.")
	}
	timeout := time.Duration(cmd.TimeoutSeconds) * time.Second
	switch {
	case timeout == 0:
		timeout = DefaultTimeout
	case timeout < 0 || timeout > MaxTimeout:
		return nil, Error(fmt.Sprintf("timeout_seconds debe estar entre 1 y %d.", int(MaxTimeout.Seconds())))
	}
	cmd.TimeoutSeconds = int(timeout.Seconds())

	start := time.Now()
	s, id, r, err := h.start(cmd)
	if err != nil {
		return nil, err
	}
	log.Printf("comando %s en %s: %q", id, s.host.Hostname, shorten(cmd.Command))

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	timedOut := false
	select {
	case <-r.done:
	case <-s.closed:
	case <-ctx.Done():
		h.cancel(s, id)
		h.finish(s, id)
		log.Printf("comando %s: cancelado por quien lo pidió", id)
		return nil, ctx.Err()
	case <-timer.C:
		timedOut = true
		h.cancel(s, id)
		select {
		case <-r.done:
		case <-s.closed:
		case <-time.After(cancelGrace):
		}
	}
	h.finish(s, id)

	select {
	case <-r.done:
	default:
		if !timedOut {
			log.Printf("comando %s: la computadora se desconectó", id)
			return nil, ErrDisconnected
		}
	}
	if timedOut {
		r.exit.ExitCode = -1
	}
	if r.exit.Error != "" {
		log.Printf("comando %s: no se ejecutó: %s", id, shorten(r.exit.Error))
		return nil, Error(r.exit.Error)
	}
	log.Printf("comando %s: código %d en %s", id, r.exit.ExitCode, time.Since(start).Round(time.Millisecond))
	return &Result{
		ExitCode:   r.exit.ExitCode,
		Stdout:     r.stdout.String(),
		Stderr:     r.stderr.String(),
		TimedOut:   timedOut,
		Truncated:  r.stdout.dropped+r.stderr.dropped > 0,
		DurationMS: time.Since(start).Milliseconds(),
	}, nil
}

func (h *Hub) start(cmd Command) (*session, string, *running, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.session
	if s == nil {
		return nil, "", nil, ErrNoHost
	}
	if len(s.running) >= maxRunning {
		return nil, "", nil, ErrBusy
	}
	id := rand.Text()[:8]
	if !s.push(Event{Type: "run", ID: id, Command: &cmd}) {
		return nil, "", nil, ErrBusy
	}
	r := &running{done: make(chan struct{})}
	s.running[id] = r
	return s, id, r, nil
}

// push nunca espera: se llama con el candado puesto.
func (s *session) push(e Event) bool {
	select {
	case s.events <- e:
		return true
	default:
		return false
	}
}

func (h *Hub) cancel(s *session, id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s.push(Event{Type: "cancel", ID: id})
}

// finish retira el comando. A partir de aquí nadie más escribe en su salida.
func (h *Hub) finish(s *session, id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(s.running, id)
}

func (h *Hub) connect(host Host) (*session, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.session != nil {
		return nil, errOccupied
	}
	h.session = &session{
		id:       rand.Text(),
		host:     host,
		events:   make(chan Event, 4*maxRunning),
		closed:   make(chan struct{}),
		lastSeen: time.Now(),
		running:  map[string]*running{},
	}
	return h.session, nil
}

func (h *Hub) disconnect(s *session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.session == s {
		h.session = nil
		close(s.closed)
	}
}

func (h *Hub) silent(s *session) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return time.Since(s.lastSeen) > silence
}

// withSession ejecuta f con el candado puesto si id es la sesión actual.
func (h *Hub) withSession(id string, f func(*session) error) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.session == nil || h.session.id != id {
		return errNoSession
	}
	h.session.lastSeen = time.Now()
	return f(h.session)
}

func (h *Hub) write(sessionID, id, stream string, p []byte) error {
	return h.withSession(sessionID, func(s *session) error {
		r := s.running[id]
		if r == nil {
			return nil // ya venció o se canceló: lo que llegue tarde se descarta
		}
		switch stream {
		case "stdout":
			r.stdout.Write(p)
		case "stderr":
			r.stderr.Write(p)
		default:
			return Error("La salida debe ser stdout o stderr.")
		}
		return nil
	})
}

func (h *Hub) exit(sessionID, id string, exit Exit) error {
	return h.withSession(sessionID, func(s *session) error {
		if r := s.running[id]; r != nil {
			r.exit = exit
			close(r.done)
			delete(s.running, id)
		}
		return nil
	})
}

func shorten(s string) string {
	const limit = 200
	if r := []rune(s); len(r) > limit {
		return string(r[:limit]) + "…"
	}
	return s
}
