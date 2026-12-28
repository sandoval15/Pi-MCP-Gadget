package backend

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"time"
)

// USB es la API que usa el programa de la computadora:
//
//	POST /session                                se presenta y se queda recibiendo eventos
//	POST /session/{session}/ping                 sigue ahí
//	POST /session/{session}/{id}/output/{stream} un trozo de salida, tal cual
//	POST /session/{session}/{id}/exit            el comando terminó
//
// host es la dirección exacta que se atiende.
func USB(hub *Hub, host string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /session", hub.serveSession)
	mux.HandleFunc("POST /session/{session}/ping", func(w http.ResponseWriter, r *http.Request) {
		answer(w, hub.withSession(r.PathValue("session"), func(*session) error { return nil }))
	})
	mux.HandleFunc("POST /session/{session}/{id}/output/{stream}", func(w http.ResponseWriter, r *http.Request) {
		chunk, err := io.ReadAll(r.Body)
		if err != nil {
			writeError(w, http.StatusBadRequest, "No se pudo leer la salida.")
			return
		}
		answer(w, hub.write(r.PathValue("session"), r.PathValue("id"), r.PathValue("stream"), chunk))
	})
	mux.HandleFunc("POST /session/{session}/{id}/exit", func(w http.ResponseWriter, r *http.Request) {
		var exit Exit
		if readJSON(w, r, &exit) {
			answer(w, hub.exit(r.PathValue("session"), r.PathValue("id"), exit))
		}
	})
	return guard(host, mux)
}

// guard deja fuera a las webs abiertas en la computadora: en un POST el navegador
// siempre manda Origin, y exigir el Host exacto corta el DNS rebinding.
func guard(host string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || r.Header.Get("Origin") != "" {
			writeError(w, http.StatusForbidden, "Aquí solo entra el programa de la unidad PI-MCP.")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, MaxChunk)
		next.ServeHTTP(w, r)
	})
}

// serveSession mantiene la respuesta abierta y escribe un evento JSON por línea.
func (h *Hub) serveSession(w http.ResponseWriter, r *http.Request) {
	var host Host
	if !readJSON(w, r, &host) {
		return
	}
	s, err := h.connect(host)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	defer h.disconnect(s)
	log.Printf("conectada %s (%s/%s, usuario %s)", host.Hostname, host.OS, host.Arch, host.User)
	defer log.Printf("desconectada %s", host.Hostname)

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	control := http.NewResponseController(w)
	encoder := json.NewEncoder(w)
	send := func(e Event) bool {
		control.SetWriteDeadline(time.Now().Add(silence))
		return encoder.Encode(e) == nil && control.Flush() == nil
	}
	if !send(Event{Type: "session", Session: s.id}) {
		return
	}
	ticker := time.NewTicker(PingEvery)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case e := <-s.events:
			if !send(e) {
				return
			}
		case <-ticker.C:
			// Al tirar del cable TCP tarda minutos en enterarse; el silencio no.
			if h.silent(s) || !send(Event{Type: "ping"}) {
				return
			}
		}
	}
}

func answer(w http.ResponseWriter, err error) {
	switch err {
	case nil:
		w.WriteHeader(http.StatusNoContent)
	case errNoSession:
		writeError(w, http.StatusGone, err.Error())
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "La petición no es válida.")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, text string) {
	writeJSON(w, status, map[string]string{"error": text})
}
