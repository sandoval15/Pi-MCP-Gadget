package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync/atomic"
)

const maxCommand = 256 << 10

// Local es la puerta del servidor MCP. Solo se sirve en un socket Unix, así que
// quién entra lo deciden los permisos del fichero.
func Local(hub *Hub) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /host", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, hub.Host())
	})
	mux.HandleFunc("POST /exec", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxCommand)
		var cmd Command
		if !readJSON(w, r, &cmd) {
			return
		}
		result, err := hub.Run(r.Context(), cmd)
		if err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
	return mux
}

// Client es el otro extremo de Local, el que usa el servidor MCP.
type Client struct {
	http    http.Client
	running atomic.Int32
}

func NewClient(socket string) *Client {
	var dialer net.Dialer
	return &Client{http: http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socket)
		},
	}}}
}

// Host devuelve nil si no hay ninguna computadora conectada.
func (c *Client) Host(ctx context.Context) (*Host, error) {
	var host *Host
	err := c.do(ctx, http.MethodGet, "/host", nil, &host)
	return host, err
}

func (c *Client) Exec(ctx context.Context, cmd Command) (*Result, error) {
	c.running.Add(1)
	defer c.running.Add(-1)
	var result Result
	if err := c.do(ctx, http.MethodPost, "/exec", cmd, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// Running dice cuántos comandos pedidos por este cliente no han terminado.
func (c *Client) Running() int { return int(c.running.Load()) }

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://backend"+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	res, err := c.http.Do(req)
	if err != nil {
		if _, ok := errors.AsType[*net.OpError](err); ok {
			return fmt.Errorf("el backend de la Pi no responde (servicio pi-backend): %w", err)
		}
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		var fail struct{ Error string }
		if err := json.NewDecoder(res.Body).Decode(&fail); err != nil || fail.Error == "" {
			return fmt.Errorf("el backend respondió %s", res.Status)
		}
		return Error(fail.Error)
	}
	return json.NewDecoder(res.Body).Decode(out)
}
