package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"pi-mcp-cli/link"
	"pi-mcp-cli/ui"
)

// pi imita a pi-backend: manda lo que entre por send y apunta lo que reciba.
type pi struct {
	mu   sync.Mutex
	got  []string
	send chan string
}

func (p *pi) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	if r.URL.Path != "/session" {
		p.mu.Lock()
		p.got = append(p.got, strings.TrimPrefix(r.URL.Path, "/session/S/")+" "+strings.TrimSpace(string(body)))
		p.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	io.WriteString(w, `{"type":"session","session":"S"}`+"\n")
	w.(http.Flusher).Flush()
	for {
		select {
		case line := <-p.send:
			if line == "corta" {
				return
			}
			io.WriteString(w, line+"\n")
			w.(http.Flusher).Flush()
		case <-r.Context().Done():
			return
		}
	}
}

func (p *pi) has(s string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return strings.Contains(strings.Join(p.got, "\n"), s)
}

type rig struct {
	*app
	t      *testing.T
	pi     *pi
	events chan link.Event
}

func newRig(t *testing.T) *rig {
	p := &pi{send: make(chan string, 8)}
	server := httptest.NewServer(p)
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(func() { stop(); server.CloseClientConnections(); server.Close() })
	addr := strings.TrimPrefix(server.URL, "http://")
	r := &rig{newApp(addr, t.TempDir()), t, p, make(chan link.Event)}
	go link.Run(ctx, addr, link.Host{Hostname: "prueba"}, r.events)
	r.until("conectar", func() bool { return r.model.Phase == ui.Waiting })
	return r
}

func (r *rig) until(what string, ok func() bool) {
	r.t.Helper()
	limit := time.After(15 * time.Second)
	for !ok() {
		select {
		case e := <-r.events:
			r.handle(e)
		case f := <-r.updates:
			f()
		case <-time.After(20 * time.Millisecond):
			r.tick(time.Now())
		case <-limit:
			r.t.Fatalf("no llegó a %s: %+v %v", what, r.model, r.pi.got)
		}
	}
}

func (r *rig) order(id, command string) {
	b, _ := json.Marshal(map[string]interface{}{"type": "run", "id": id, "command": command, "timeout_seconds": 60})
	r.pi.send <- string(b)
}

func (r *rig) press(key rune) { r.key(tcell.NewEventKey(tcell.KeyRune, key, 0)) }

func (r *rig) read() { r.asked = r.asked.Add(-readTime) }

func TestApproveAndRefuse(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.order("1", "echo hola")
	r.order("2", "echo no")
	r.until("preguntar", func() bool { return r.model.Phase == ui.Asking && len(r.queue) == 1 })
	r.press('s')
	if r.model.Phase != ui.Asking {
		t.Fatal("aprobó un comando recién aparecido")
	}
	r.read()
	r.press('s')
	r.until("terminar el primero", func() bool { return r.pi.has(`1/exit {"error":"","exit_code":0}`) && r.model.Command == "echo no" })
	if !r.pi.has("1/output/stdout hola") {
		t.Fatalf("salida: %v", r.pi.got)
	}
	r.read()
	r.press('n')
	r.until("rechazar", func() bool { return r.pi.has("2/exit") && r.pi.has("rechazó") })
	if r.pi.has("2/output") {
		t.Fatal("ejecutó un comando rechazado")
	}
}

func TestAutoNeedsConfirmation(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.press('a')
	if r.model.Auto || !r.model.Confirm {
		t.Fatal("activó el modo automático sin confirmar")
	}
	r.press('s')
	r.order("1", "echo hola")
	r.until("ejecutar solo", func() bool { return r.pi.has("1/exit") && r.model.Result != nil })
	r.press('a')
	r.order("2", "echo hola")
	r.until("volver a preguntar", func() bool { return r.model.Phase == ui.Asking })
}

func TestCancelAndLost(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.order("1", "echo hola")
	r.until("preguntar", func() bool { return r.model.Phase == ui.Asking })
	r.pi.send <- `{"type":"cancel","id":"1"}`
	r.until("cancelar", func() bool { return r.model.Phase == ui.Waiting && r.pi.has("a tiempo") })
	r.order("2", "echo hola")
	r.until("preguntar otra vez", func() bool { return r.model.Phase == ui.Asking })
	r.pi.send <- "corta"
	r.until("notar el corte", func() bool { return r.model.Phase == ui.Connecting && r.current == nil })
	r.until("reconectar", func() bool { return r.model.Phase == ui.Waiting })
}
