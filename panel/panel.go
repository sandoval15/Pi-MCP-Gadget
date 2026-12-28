// Package panel es la página web de la Pi. Cada sección registra sus rutas con
// private y añade su <section> en web/index.html.
package panel

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"

	"pi-mcp-gadget/wifi"
)

//go:embed web
var web embed.FS

type userError string

func (e userError) Error() string { return string(e) }

type Panel struct {
	auth *auth
	mux  *http.ServeMux
}

// New crea la página. host es la dirección exacta con la que se abre.
func New(host, passwordFile string, networks *wifi.Manager) (http.Handler, error) {
	a, err := loadAuth(passwordFile)
	if err != nil {
		return nil, err
	}
	files, err := fs.Sub(web, "web")
	if err != nil {
		return nil, err
	}
	p := &Panel{auth: a, mux: http.NewServeMux()}
	p.mux.Handle("GET /", http.FileServerFS(files))
	p.mux.HandleFunc("GET /api/session", p.getSession)
	p.mux.HandleFunc("POST /api/session", p.postSession)
	registerWifi(p, networks)
	return guard(host, http.NewCrossOriginProtection().Handler(p.mux)), nil
}

// guard exige el Host exacto: sin esto, una web cualquiera abierta en la PC
// podría apuntar su dominio a la Pi (DNS rebinding) y usar la página.
func guard(host string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "Abre la página en http://"+host, http.StatusMisdirectedRequest)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		next.ServeHTTP(w, r)
	})
}

// private registra una ruta que exige haber entrado con la contraseña.
func (p *Panel) private(pattern string, handler http.HandlerFunc) {
	p.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if !p.auth.valid(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Escribe la contraseña de la página."})
			return
		}
		handler(w, r)
	})
}

func (p *Panel) getSession(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"configured": p.auth.configured(), "authenticated": p.auth.valid(r)})
}

func (p *Panel) postSession(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	token, err := p.auth.login(body.Password)
	if err != nil {
		writeError(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: 365 * 24 * 3600, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	writeJSON(w, http.StatusOK, map[string]bool{"authenticated": true})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "La petición no es válida."})
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// message separa lo que se puede mostrar de los fallos internos, que van al registro.
func message(err error) (string, bool) {
	var user userError
	var network wifi.Error
	if errors.As(err, &user) || errors.As(err, &network) {
		return err.Error(), true
	}
	log.Printf("error: %v", err)
	return "La Pi no pudo completar la operación. Mira el registro con journalctl -u pi-panel.", false
}

func writeError(w http.ResponseWriter, err error) {
	text, user := message(err)
	status := http.StatusInternalServerError
	if user {
		status = http.StatusBadRequest
	}
	writeJSON(w, status, map[string]string{"error": text})
}
