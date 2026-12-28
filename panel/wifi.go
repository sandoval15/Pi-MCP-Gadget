package panel

import (
	"context"
	"net/http"
	"sync"
	"time"

	"pi-mcp-gadget/wifi"
)

// job es el último cambio de red. Conectar tarda y puede cortar la conexión con
// la página, así que se hace aparte y la página pregunta cómo va. El resultado se
// entrega una vez: si no, un fallo viejo reaparecería al recargar.
type job struct {
	SSID    string `json:"ssid"`
	Running bool   `json:"running"`
	Error   string `json:"error"`
}

type wifiSection struct {
	manager *wifi.Manager
	mu      sync.Mutex
	last    *job
}

func registerWifi(p *Panel, manager *wifi.Manager) {
	s := &wifiSection{manager: manager}
	p.private("GET /api/wifi", s.list)
	p.private("GET /api/wifi/job", s.status)
	p.private("POST /api/wifi", s.save)
	p.private("POST /api/wifi/connect", s.connect)
	p.private("DELETE /api/wifi/{uuid}", s.forget)
}

func (s *wifiSection) list(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	profiles, err := s.manager.Profiles(ctx)
	if err != nil {
		writeError(w, err)
		return
	}
	networks, err := s.manager.Scan(ctx, r.URL.Query().Has("scan"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"saved": profiles, "networks": networks})
}

func (s *wifiSection) status(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"job": s.last})
	if s.last != nil && !s.last.Running {
		s.last = nil
	}
}

func (s *wifiSection) save(w http.ResponseWriter, r *http.Request) {
	var req wifi.Request
	if !readJSON(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.manager.Save(ctx, req); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"saved": true})
}

func (s *wifiSection) connect(w http.ResponseWriter, r *http.Request) {
	var req wifi.Request
	if !readJSON(w, r, &req) {
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last != nil && s.last.Running {
		writeError(w, userError("La Pi ya está cambiando de red. Espera a que termine."))
		return
	}
	current := &job{SSID: req.SSID, Running: true}
	s.last = current
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		err := s.manager.Connect(ctx, req)
		s.mu.Lock()
		defer s.mu.Unlock()
		current.Running = false
		if err != nil {
			current.Error, _ = message(err)
		}
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"job": current})
}

func (s *wifiSection) forget(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.manager.Forget(ctx, r.PathValue("uuid")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"forgotten": true})
}
