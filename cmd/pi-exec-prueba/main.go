// pi-exec-prueba es un cliente mínimo para probar el backend desde la
// computadora. El programa definitivo de la unidad PI-MCP lo sustituirá.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"pi-mcp-gadget/backend"
)

type client struct {
	base    string
	auto    bool
	answers chan string
	ask     sync.Mutex

	mu      sync.Mutex
	cancels map[string]context.CancelFunc
}

func main() {
	addr := flag.String("addr", "10.55.0.1:8081", "dirección de pi-backend")
	auto := flag.Bool("auto", false, "ejecuta sin preguntar cada comando")
	flag.Parse()

	c := &client{auto: *auto, answers: make(chan string), cancels: map[string]context.CancelFunc{}}
	go func() {
		for in := bufio.NewScanner(os.Stdin); in.Scan(); {
			c.answers <- strings.ToLower(strings.TrimSpace(in.Text()))
		}
	}()
	if err := c.serve("http://" + *addr); err != nil {
		log.Fatal(err)
	}
}

func (c *client) serve(root string) error {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	body, err := json.Marshal(describe())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, root+"/session", bytes.NewReader(body))
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		text, _ := io.ReadAll(res.Body)
		return fmt.Errorf("%s: %s", res.Status, text)
	}

	// Si la Pi deja de mandar pings, se corta la lectura.
	quiet := time.AfterFunc(3*backend.PingEvery, stop)
	for events := json.NewDecoder(res.Body); ; {
		var e backend.Event
		if err := events.Decode(&e); err != nil {
			return fmt.Errorf("se perdió la conexión con la Pi: %w", err)
		}
		quiet.Reset(3 * backend.PingEvery)
		switch e.Type {
		case "session":
			c.base = root + "/session/" + e.Session + "/"
			go c.keepAlive(ctx)
			log.Print("conectado; esperando comandos (Ctrl+C para salir)")
		case "run":
			runCtx, cancel := context.WithCancel(ctx)
			c.mu.Lock()
			c.cancels[e.ID] = cancel
			c.mu.Unlock()
			go c.run(runCtx, e.ID, *e.Command)
		case "cancel":
			c.forget(e.ID)
		}
	}
}

func (c *client) forget(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cancel := c.cancels[id]; cancel != nil {
		cancel()
		delete(c.cancels, id)
	}
}

func (c *client) keepAlive(ctx context.Context) {
	for range time.Tick(backend.PingEvery) {
		if ctx.Err() != nil {
			return
		}
		c.post("ping", nil)
	}
}

func (c *client) run(ctx context.Context, id string, cmd backend.Command) {
	defer c.forget(id)
	fmt.Printf("\n[%s] %s\n", id, cmd.Command)
	exit := backend.Exit{ExitCode: -1}
	if err := c.approve(ctx); err != nil {
		exit.Error = err.Error()
	} else {
		exit = c.execute(ctx, id, cmd)
	}
	fmt.Printf("[%s] código %d %s\n", id, exit.ExitCode, exit.Error)
	body, _ := json.Marshal(exit)
	c.post(id+"/exit", body)
}

func (c *client) approve(ctx context.Context) error {
	if c.auto {
		return nil
	}
	c.ask.Lock()
	defer c.ask.Unlock()
	fmt.Print("¿Ejecutar? (s/N) ")
	select {
	case answer := <-c.answers:
		if answer == "s" {
			return nil
		}
		return errors.New("La persona rechazó el comando. No se ejecutó.")
	case <-ctx.Done():
		return errors.New("Nadie aprobó el comando a tiempo. No se ejecutó.")
	}
}

func (c *client) execute(ctx context.Context, id string, cmd backend.Command) backend.Exit {
	p := shell(ctx, cmd.Command)
	p.Dir = cmd.Cwd
	p.Stdout = &stream{c, id + "/output/stdout"}
	p.Stderr = &stream{c, id + "/output/stderr"}
	p.WaitDelay = time.Second
	p.Cancel = func() error {
		if runtime.GOOS == "windows" {
			return exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(p.Process.Pid)).Run()
		}
		return p.Process.Kill()
	}
	err := p.Run()
	if p.ProcessState == nil {
		return backend.Exit{ExitCode: -1, Error: "No se pudo iniciar el comando: " + err.Error()}
	}
	return backend.Exit{ExitCode: p.ProcessState.ExitCode()}
}

func shell(ctx context.Context, command string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command",
			"[Console]::OutputEncoding = [Text.Encoding]::UTF8; "+command)
	}
	return exec.CommandContext(ctx, "sh", "-c", command)
}

type stream struct {
	c    *client
	path string
}

func (s *stream) Write(p []byte) (int, error) {
	for rest := p; len(rest) > 0; {
		n := min(len(rest), backend.MaxChunk)
		if err := s.c.post(s.path, rest[:n]); err != nil {
			return 0, err
		}
		rest = rest[n:]
	}
	return len(p), nil
}

func (c *client) post(path string, body []byte) error {
	res, err := http.Post(c.base+path, "application/octet-stream", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("la Pi respondió %s", res.Status)
	}
	return nil
}

func describe() backend.Host {
	h := backend.Host{OS: runtime.GOOS, Arch: runtime.GOARCH, Shell: "sh"}
	if runtime.GOOS == "windows" {
		h.Shell = "Windows PowerShell 5.1"
	}
	h.Hostname, _ = os.Hostname()
	h.Cwd, _ = os.Getwd()
	if u, err := user.Current(); err == nil {
		h.User = u.Username
	}
	return h
}
