package test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pi-mcp-gadget/backend"
)

type pc struct {
	t      *testing.T
	url    string
	id     string
	events *json.Decoder
	stop   func()
}

// startBackend abre las dos puertas y devuelve el cliente del MCP y la del USB.
func startBackend(t *testing.T) (*backend.Client, *httptest.Server) {
	t.Helper()
	hub := backend.NewHub()
	usb := httptest.NewUnstartedServer(nil)
	usb.Config.Handler = backend.USB(hub, usb.Listener.Addr().String())
	usb.Config.ReadTimeout = 300 * time.Millisecond
	usb.Start()

	socket := filepath.Join(t.TempDir(), "s")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	local := &http.Server{Handler: backend.Local(hub), ReadTimeout: 300 * time.Millisecond}
	go local.Serve(listener)
	t.Cleanup(func() { usb.CloseClientConnections(); usb.Close(); local.Close() })
	return backend.NewClient(socket), usb
}

func connect(t *testing.T, usb *httptest.Server) *pc {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, "POST", usb.URL+"/session", strings.NewReader(`{"hostname":"pc","os":"windows"}`))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	p := &pc{t: t, url: usb.URL, events: json.NewDecoder(res.Body), stop: cancel}
	p.id = p.next("session").Session
	return p
}

func (p *pc) next(kind string) backend.Event {
	p.t.Helper()
	var e backend.Event
	if err := p.events.Decode(&e); err != nil || e.Type != kind {
		p.t.Fatalf("esperaba %s: %+v %v", kind, e, err)
	}
	return e
}

func (p *pc) post(path, body string) int {
	p.t.Helper()
	res, err := http.Post(p.url+"/session/"+p.id+"/"+path, "", strings.NewReader(body))
	if err != nil {
		p.t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

type answer struct {
	result *backend.Result
	err    error
}

func execAsync(ctx context.Context, c *backend.Client, cmd backend.Command) chan answer {
	ch := make(chan answer, 1)
	go func() {
		r, err := c.Exec(ctx, cmd)
		ch <- answer{r, err}
	}()
	return ch
}

func TestExecRoundTrip(t *testing.T) {
	client, usb := startBackend(t)
	if host, err := client.Host(t.Context()); host != nil || err != nil {
		t.Fatalf("sin computadora: %v %v", host, err)
	}
	if _, err := client.Exec(t.Context(), backend.Command{Command: "x"}); err != backend.ErrNoHost {
		t.Fatalf("sin computadora: %v", err)
	}

	p := connect(t, usb)
	if host, err := client.Host(t.Context()); err != nil || host == nil || host.Hostname != "pc" {
		t.Fatalf("host: %+v %v", host, err)
	}
	got := execAsync(t.Context(), client, backend.Command{Command: "dir", Cwd: `C:\`})
	e := p.next("run")
	if e.Command.Command != "dir" || e.Cwd != `C:\` || e.TimeoutSeconds != 60 {
		t.Fatalf("evento: %+v", e.Command)
	}
	// Más que el ReadTimeout: un comando lento no puede cortar la conexión.
	time.Sleep(700 * time.Millisecond)
	p.post(e.ID+"/output/stdout", "ho")
	p.post(e.ID+"/output/stdout", "la")
	p.post(e.ID+"/output/stderr", "ay\xff")
	if code := p.post(e.ID+"/exit", `{"exit_code":3}`); code != 204 {
		t.Fatalf("exit: %d", code)
	}
	a := <-got
	if a.err != nil || a.result.Stdout != "hola" || a.result.Stderr != "ay\uFFFD" || a.result.ExitCode != 3 || a.result.TimedOut {
		t.Fatalf("%+v %v", a.result, a.err)
	}
}

func TestExecRejectedTimeoutAndCancel(t *testing.T) {
	client, usb := startBackend(t)
	p := connect(t, usb)

	got := execAsync(t.Context(), client, backend.Command{Command: "x"})
	p.post(p.next("run").ID+"/exit", `{"error":"rechazado"}`)
	if a := <-got; a.err != backend.Error("rechazado") {
		t.Fatalf("rechazo: %v", a.err)
	}

	got = execAsync(t.Context(), client, backend.Command{Command: "x", TimeoutSeconds: 1})
	id := p.next("run").ID
	p.post(id+"/output/stdout", "parcial")
	if e := p.next("cancel"); e.ID != id {
		t.Fatalf("cancel: %+v", e)
	}
	p.post(id+"/exit", `{"exit_code":1}`)
	if a := <-got; a.err != nil || !a.result.TimedOut || a.result.ExitCode != -1 || a.result.Stdout != "parcial" {
		t.Fatalf("plazo: %+v %v", a.result, a.err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	got = execAsync(ctx, client, backend.Command{Command: "x"})
	id = p.next("run").ID
	cancel()
	if e := p.next("cancel"); e.ID != id {
		t.Fatalf("cancel: %+v", e)
	}
	if a := <-got; !errors.Is(a.err, context.Canceled) {
		t.Fatalf("cancelado: %v", a.err)
	}
	if code := p.post(id+"/output/stdout", "tarde"); code != 204 {
		t.Fatalf("salida tardía: %d", code)
	}
}

func TestExecDisconnect(t *testing.T) {
	client, usb := startBackend(t)
	p := connect(t, usb)
	got := execAsync(t.Context(), client, backend.Command{Command: "x"})
	p.next("run")
	p.stop()
	if a := <-got; a.err != backend.ErrDisconnected {
		t.Fatalf("%v", a.err)
	}
	if code := p.post("ping", ""); code != http.StatusGone {
		t.Fatalf("ping sin sesión: %d", code)
	}
	connect(t, usb)
}

func TestExecOutputIsBounded(t *testing.T) {
	client, usb := startBackend(t)
	p := connect(t, usb)
	got := execAsync(t.Context(), client, backend.Command{Command: "x"})
	id := p.next("run").ID
	p.post(id+"/output/stdout", "principio")
	for range 10 {
		p.post(id+"/output/stdout", strings.Repeat("x", backend.MaxChunk))
	}
	p.post(id+"/output/stdout", "final")
	p.post(id+"/exit", `{}`)
	a := <-got
	if a.err != nil {
		t.Fatal(a.err)
	}
	out := a.result.Stdout
	if !a.result.Truncated || len(out) > 40<<10 || !strings.HasPrefix(out, "principio") || !strings.HasSuffix(out, "final") {
		t.Fatalf("truncated=%v len=%d", a.result.Truncated, len(out))
	}
}

func TestUSBDoor(t *testing.T) {
	_, usb := startBackend(t)
	connect(t, usb)
	do := func(path string, change func(*http.Request)) int {
		req, _ := http.NewRequest("POST", usb.URL+path, strings.NewReader("{}"))
		change(req)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	for name, c := range map[string]struct {
		path   string
		change func(*http.Request)
		want   int
	}{
		"segundo programa":    {"/session", func(*http.Request) {}, 409},
		"web con Origin":      {"/session", func(r *http.Request) { r.Header.Set("Origin", "http://malo.example") }, 403},
		"DNS rebinding":       {"/session", func(r *http.Request) { r.Host = "malo.example" }, 403},
		"sesión inventada":    {"/session/otra/ping", func(*http.Request) {}, 410},
		"pedir comandos aquí": {"/exec", func(*http.Request) {}, 404},
	} {
		if got := do(c.path, c.change); got != c.want {
			t.Errorf("%s: %d, esperaba %d", name, got, c.want)
		}
	}
}
