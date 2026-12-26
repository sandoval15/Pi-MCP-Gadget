package test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pi-mcp-gadget/mcp"
)

const token = "0123456789abcdef0123456789abcdef"

const meta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`

type reply struct {
	ID     json.RawMessage
	Result map[string]any
	Error  *struct {
		Code int
		Data map[string]any
	}
}

func handler() http.Handler {
	s := mcp.NewServer("prueba", "1")
	s.AddTool(mcp.Tool{
		Name:        "eco",
		InputSchema: json.RawMessage(`{"type":"object"}`),
		Run: func(_ context.Context, args json.RawMessage) (any, error) {
			var in struct{ Texto string }
			if err := mcp.DecodeArgs(args, &in); err != nil {
				return nil, err
			}
			if in.Texto == "falla" {
				return nil, errors.New("fallo a propósito")
			}
			return in, nil
		},
	})
	return mcp.NewHandler(s, token)
}

func post(t *testing.T, body string, headers ...string) (int, reply) {
	t.Helper()
	r := httptest.NewRequest("POST", "/mcp", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	handler().ServeHTTP(w, r)
	var res reply
	if w.Body.Len() > 0 && w.Header().Get("Content-Type") == "application/json" {
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatalf("respuesta ilegible %q: %v", w.Body, err)
		}
	}
	return w.Code, res
}

func modern(method, name string) []string {
	h := []string{"MCP-Protocol-Version", "2026-07-28", "Mcp-Method", method}
	if name != "" {
		h = append(h, "Mcp-Name", name)
	}
	return h
}

func TestModernFlow(t *testing.T) {
	code, res := post(t, `{"jsonrpc":"2.0","id":"a","method":"server/discover","params":{`+meta+`}}`, modern("server/discover", "")...)
	if code != 200 || string(res.ID) != `"a"` || res.Result["resultType"] != "complete" ||
		res.Result["supportedVersions"].([]any)[0] != "2026-07-28" || res.Result["ttlMs"] == nil || res.Result["_meta"] == nil {
		t.Fatalf("discover: %d %+v", code, res)
	}

	code, res = post(t, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{`+meta+`}}`, modern("tools/list", "")...)
	if code != 200 || len(res.Result["tools"].([]any)) != 1 || res.Result["cacheScope"] != "private" {
		t.Fatalf("tools/list: %d %+v", code, res)
	}

	call := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"eco","arguments":{"Texto":"hola"},` + meta + `}}`
	for _, name := range []string{"eco", "=?base64?ZWNv?="} {
		code, res = post(t, call, modern("tools/call", name)...)
		if code != 200 || res.Result["isError"] != false || res.Result["structuredContent"].(map[string]any)["Texto"] != "hola" {
			t.Fatalf("tools/call con Mcp-Name %q: %d %+v", name, code, res)
		}
	}
}

func TestLegacyFlow(t *testing.T) {
	for asked, want := range map[string]string{"2025-11-25": "2025-11-25", "2025-06-18": "2025-06-18", "2024-11-05": "2025-11-25"} {
		code, res := post(t, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"`+asked+`"}}`)
		if code != 200 || res.Result["protocolVersion"] != want {
			t.Fatalf("initialize %s: %d %+v", asked, code, res)
		}
	}
	if code, _ := post(t, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); code != 202 {
		t.Fatalf("notificación: %d", code)
	}
	v := []string{"MCP-Protocol-Version", "2025-11-25"}
	if code, res := post(t, `{"jsonrpc":"2.0","id":2,"method":"ping"}`, v...); code != 200 || res.Error != nil || res.Result == nil {
		t.Fatalf("ping: %d %+v", code, res)
	}
	code, res := post(t, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"eco"}}`, v...)
	if code != 200 || res.Result["isError"] != false || res.Result["resultType"] != nil {
		t.Fatalf("tools/call: %d %+v", code, res)
	}
}

func TestToolErrorsReachTheModel(t *testing.T) {
	for _, args := range []string{`{"Texto":"falla"}`, `{"otro":1}`} {
		code, res := post(t, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"eco","arguments":`+args+`}}`)
		if code != 200 || res.Error != nil || res.Result["isError"] != true {
			t.Errorf("%s: %d %+v", args, code, res)
		}
	}
}

func TestProtocolErrors(t *testing.T) {
	list := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{` + meta + `}}`
	call := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"eco",` + meta + `}}`
	cases := []struct {
		name, body string
		headers    []string
		status     int
		code       int
	}{
		{"json roto", `{`, nil, 400, -32700},
		{"lote", `[]`, nil, 400, -32600},
		{"id null", `{"jsonrpc":"2.0","id":null,"method":"ping"}`, nil, 400, -32600},
		{"id decimal", `{"jsonrpc":"2.0","id":1.5,"method":"ping"}`, nil, 400, -32600},
		{"id objeto", `{"jsonrpc":"2.0","id":{},"method":"ping"}`, nil, 400, -32600},
		{"sin method", `{"jsonrpc":"2.0","id":1}`, nil, 400, -32600},
		{"versión desconocida", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, []string{"MCP-Protocol-Version", "1900-01-01"}, 400, -32022},
		{"moderna sin _meta", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, modern("tools/list", ""), 400, -32602},
		{"moderna sin cabeceras", list, nil, 400, -32020},
		{"método distinto", list, modern("tools/call", ""), 400, -32020},
		{"nombre distinto", call, modern("tools/call", "otra"), 400, -32020},
		{"sin nombre", call, modern("tools/call", ""), 400, -32020},
		{"método moderno inexistente", strings.ReplaceAll(list, "tools/list", "ping"), modern("ping", ""), 404, -32601},
		{"método legacy inexistente", `{"jsonrpc":"2.0","id":1,"method":"nada"}`, nil, 200, -32601},
		{"herramienta desconocida", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"nada"}}`, nil, 200, -32602},
		{"tools/call sin params", `{"jsonrpc":"2.0","id":1,"method":"tools/call"}`, nil, 200, -32602},
		{"arguments no objeto", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"eco","arguments":[1]}}`, nil, 200, -32602},
	}
	for _, c := range cases {
		status, res := post(t, c.body, c.headers...)
		if status != c.status || res.Error == nil || res.Error.Code != c.code {
			t.Errorf("%s: estado %d, respuesta %+v", c.name, status, res)
		}
	}
}

func TestHTTPRejections(t *testing.T) {
	ping := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	for _, auth := range []string{"", "Bearer", "Bearer ", token, "Basic " + token, "Bearer " + token + "x"} {
		if code, _ := post(t, ping, "Authorization", auth); code != 401 {
			t.Errorf("Authorization %q: %d", auth, code)
		}
	}
	if code, _ := post(t, ping, "Origin", "https://ejemplo.com"); code != 403 {
		t.Errorf("Origin: %d", code)
	}
	if code, _ := post(t, strings.Repeat(" ", 1<<20)+ping); code != 413 {
		t.Errorf("cuerpo grande: %d", code)
	}
	for _, method := range []string{"GET", "DELETE"} {
		r := httptest.NewRequest(method, "/mcp", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		handler().ServeHTTP(w, r)
		if w.Code != 405 || w.Header().Get("Allow") != "POST" {
			t.Errorf("%s: %d", method, w.Code)
		}
	}
}
