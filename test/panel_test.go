package test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pi-mcp-gadget/panel"
	"pi-mcp-gadget/wifi"
)

const panelHost = "10.55.0.1"

func newPanel(t *testing.T, path string) http.Handler {
	t.Helper()
	h, err := panel.New(panelHost, path, wifi.NewManager((&fakeNmcli{}).run, "wlan0"))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func call(h http.Handler, method, path, body string, change func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+panelHost+path, strings.NewReader(body))
	if change != nil {
		change(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestPanelSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "password")
	h := newPanel(t, path)
	if w := call(h, "GET", "/api/wifi", "", nil); w.Code != http.StatusUnauthorized {
		t.Errorf("sin sesión: %d", w.Code)
	}
	if w := call(h, "POST", "/api/session", `{"password":"corta"}`, nil); w.Code != http.StatusBadRequest {
		t.Errorf("contraseña corta: %d", w.Code)
	}
	w := call(h, "POST", "/api/session", `{"password":"clave de prueba"}`, nil)
	if w.Code != http.StatusOK || len(w.Result().Cookies()) != 1 {
		t.Fatalf("crear contraseña: %d", w.Code)
	}
	cookie := w.Result().Cookies()[0]

	h = newPanel(t, path)
	withCookie := func(r *http.Request) { r.AddCookie(cookie) }
	if w := call(h, "GET", "/api/wifi", "", withCookie); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Cafe: centro") {
		t.Errorf("la sesión no sobrevive al reinicio: %d %s", w.Code, w.Body)
	}
	if w := call(h, "POST", "/api/session", `{"password":"otra contraseña"}`, nil); w.Code != http.StatusBadRequest {
		t.Errorf("contraseña equivocada: %d", w.Code)
	}

	if w := call(h, "POST", "/api/wifi/connect", `{"ssid":"Nueva red","password":"12345678"}`, withCookie); w.Code != http.StatusAccepted {
		t.Fatalf("conectar: %d %s", w.Code, w.Body)
	}
	for range 100 {
		if w := call(h, "GET", "/api/wifi/job", "", withCookie); strings.Contains(w.Body.String(), `"running":false`) {
			if !strings.Contains(w.Body.String(), `"error":""`) {
				t.Error(w.Body)
			}
			if w := call(h, "GET", "/api/wifi/job", "", withCookie); !strings.Contains(w.Body.String(), `"job":null`) {
				t.Errorf("el resultado se repite al recargar: %s", w.Body)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("el cambio de red no terminó")
}

func TestPanelRejectsOtherSites(t *testing.T) {
	h := newPanel(t, filepath.Join(t.TempDir(), "password"))
	if w := call(h, "GET", "/", "", func(r *http.Request) { r.Host = "ejemplo.com" }); w.Code != http.StatusMisdirectedRequest {
		t.Errorf("Host ajeno: %d", w.Code)
	}
	if w := call(h, "POST", "/api/session", `{"password":"clave de prueba"}`, func(r *http.Request) { r.Header.Set("Origin", "http://ejemplo.com") }); w.Code != http.StatusForbidden {
		t.Errorf("Origin ajeno: %d", w.Code)
	}
}
