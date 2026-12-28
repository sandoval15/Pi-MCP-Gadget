// Package link habla con pi-backend por el cable USB: recibe comandos y
// devuelve su salida. Los mensajes están definidos en ../backend/protocol.go.
package link

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	pingEvery = 5 * time.Second
	silence   = 3 * pingEvery
	maxChunk  = 32 << 10
)

// Host es lo que se cuenta de este equipo al conectarse.
type Host struct {
	Hostname string `json:"hostname"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	User     string `json:"user"`
	Shell    string `json:"shell"`
	Cwd      string `json:"cwd"`
}

type Kind int

const (
	Connected Kind = iota
	Lost
	Asked
	Cancelled
)

type Event struct {
	Kind    Kind
	Request *Request // en Asked y Cancelled
	Err     error    // en Lost
}

// Request es un comando pedido. Su contexto se cancela si vence el plazo, si
// quien lo pidió se marcha o si se pierde la conexión.
type Request struct {
	ID, Command, Cwd string
	Deadline         time.Time
	Context          context.Context

	cancel context.CancelFunc
	s      *session
}

type session struct {
	http *http.Client
	base string

	mu   sync.Mutex
	live map[string]*Request
}

// Run mantiene la conexión hasta que termina ctx y avisa de todo por events.
func Run(ctx context.Context, addr string, host Host, events chan<- Event) {
	client := &http.Client{Transport: &http.Transport{
		// Sin proxy: la Pi está al otro lado del cable, no en la red del equipo.
		DialContext: (&net.Dialer{Timeout: 3 * time.Second}).DialContext,
	}}
	for {
		err := connect(ctx, client, "http://"+addr, host, events)
		if ctx.Err() != nil {
			return
		}
		events <- Event{Kind: Lost, Err: err}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func connect(parent context.Context, client *http.Client, root string, host Host, events chan<- Event) error {
	ctx, stop := context.WithCancel(parent)
	defer stop()
	// Si la Pi deja de dar señales, se corta: TCP tardaría minutos en notarlo.
	quiet := time.AfterFunc(silence, stop)
	defer quiet.Stop()

	body, err := json.Marshal(host)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, root+"/session", bytes.NewReader(body))
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("Conecta el cable USB")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		var fail struct{ Error string }
		if json.NewDecoder(res.Body).Decode(&fail) == nil && fail.Error != "" {
			return errors.New(fail.Error)
		}
		return fmt.Errorf("La Pi respondió %s", res.Status)
	}

	s := &session{http: client, live: map[string]*Request{}}
	for decoder := json.NewDecoder(res.Body); ; {
		var e struct {
			Type, Session, ID, Command, Cwd string
			TimeoutSeconds                  int `json:"timeout_seconds"`
		}
		if err := decoder.Decode(&e); err != nil {
			return errors.New("Se perdió la conexión")
		}
		quiet.Reset(silence)
		switch e.Type {
		case "session":
			s.base = root + "/session/" + e.Session + "/"
			go s.keepAlive(ctx)
			events <- Event{Kind: Connected}
		case "run":
			deadline := time.Now().Add(time.Duration(e.TimeoutSeconds) * time.Second)
			r := &Request{ID: e.ID, Command: e.Command, Cwd: e.Cwd, Deadline: deadline, s: s}
			r.Context, r.cancel = context.WithCancel(ctx)
			s.mu.Lock()
			s.live[e.ID] = r
			s.mu.Unlock()
			events <- Event{Kind: Asked, Request: r}
		case "cancel":
			if r := s.forget(e.ID); r != nil {
				events <- Event{Kind: Cancelled, Request: r}
			}
		}
	}
}

func (s *session) forget(id string) *Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.live[id]
	if r != nil {
		r.cancel()
		delete(s.live, id)
	}
	return r
}

func (s *session) keepAlive(ctx context.Context) {
	ticker := time.NewTicker(pingEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.post("ping", nil)
		}
	}
}

// Output manda un trozo de salida; stream es "stdout" o "stderr".
func (r *Request) Output(stream string, p []byte) error {
	for len(p) > 0 {
		n := len(p)
		if n > maxChunk {
			n = maxChunk
		}
		if err := r.s.post(r.ID+"/output/"+stream, p[:n]); err != nil {
			return err
		}
		p = p[n:]
	}
	return nil
}

func (r *Request) Exit(code int) error { return r.end(code, "") }

// Refuse cierra el comando sin haberlo ejecutado.
func (r *Request) Refuse(reason string) error { return r.end(-1, reason) }

func (r *Request) end(code int, reason string) error {
	r.s.forget(r.ID)
	body, err := json.Marshal(map[string]interface{}{"exit_code": code, "error": reason})
	if err != nil {
		return err
	}
	return r.s.post(r.ID+"/exit", body)
}

// post no usa el contexto del comando: también hay que contar que se canceló.
func (s *session) post(path string, body []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	res, err := s.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	io.Copy(io.Discard, res.Body)
	if res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("la Pi respondió %s", res.Status)
	}
	return nil
}
