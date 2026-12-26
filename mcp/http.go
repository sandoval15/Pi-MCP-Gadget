package mcp

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
)

const (
	maxBody = 1 << 20

	metaVersion      = "io.modelcontextprotocol/protocolVersion"
	metaCapabilities = "io.modelcontextprotocol/clientCapabilities"
	metaServerInfo   = "io.modelcontextprotocol/serverInfo"
)

type handler struct {
	server *Server
	token  [sha256.Size]byte
}

func NewHandler(s *Server, token string) http.Handler {
	return &handler{server: s, token: sha256.Sum256([]byte(token))}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Solo un navegador manda Origin, y ninguna web tiene por qué llamar aquí.
	if origin := r.Header.Get("Origin"); origin != "" {
		log.Printf("rechazado: petición desde el origen %q", origin)
		http.Error(w, "origen no permitido", http.StatusForbidden)
		return
	}
	if !h.authorized(r) {
		log.Printf("rechazado: %s sin token válido", r.Method)
		w.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(w, "no autorizado", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "usa POST", http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		status := http.StatusBadRequest
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			status = http.StatusRequestEntityTooLarge
		}
		http.Error(w, "no se pudo leer el cuerpo", status)
		return
	}

	req, rpcErr := parseRequest(body)
	if rpcErr != nil {
		reply(w, http.StatusBadRequest, req, nil, rpcErr)
		return
	}
	if req.isNotification() {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	modern, rpcErr := negotiate(r.Header, req)
	if rpcErr != nil {
		reply(w, http.StatusBadRequest, req, nil, rpcErr)
		return
	}

	if !modern {
		result, rpcErr := h.server.handleLegacy(r.Context(), req)
		reply(w, http.StatusOK, req, result, rpcErr)
		return
	}
	result, rpcErr := h.server.handleModern(r.Context(), req)
	status := http.StatusOK
	if rpcErr != nil && rpcErr.Code == codeMethodNotFound {
		status = http.StatusNotFound
	}
	reply(w, status, req, result, rpcErr)
}

// Comparar los hashes iguala las longitudes, que ConstantTimeCompare sí delata.
func (h *handler) authorized(r *http.Request) bool {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return strings.EqualFold(scheme, "Bearer") && subtle.ConstantTimeCompare(sum[:], h.token[:]) == 1
}

// negotiate decide la era de la petición y, si es moderna, valida que las
// cabeceras digan lo mismo que el cuerpo.
func negotiate(header http.Header, req *request) (modern bool, _ *rpcError) {
	var params struct {
		Name string                     `json:"name"`
		Meta map[string]json.RawMessage `json:"_meta"`
	}
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return false, errorf(codeInvalidParams, "params inválidos")
		}
	}

	headerVersion := header.Get("MCP-Protocol-Version")
	rawVersion, hasMeta := params.Meta[metaVersion]
	if !hasMeta {
		switch {
		case req.Method == "initialize", headerVersion == "", slices.Contains(legacyVersions, headerVersion):
			return false, nil
		case headerVersion == modernVersion:
			return false, errorf(codeInvalidParams, "falta _meta[%q]", metaVersion)
		}
		return false, unsupported(headerVersion)
	}

	var version string
	if err := json.Unmarshal(rawVersion, &version); err != nil {
		return false, errorf(codeInvalidParams, "_meta[%q] debe ser una cadena", metaVersion)
	}
	if headerVersion != version {
		return false, mismatch("MCP-Protocol-Version", headerVersion, version)
	}
	if slices.Contains(legacyVersions, version) {
		return false, nil
	}
	if version != modernVersion {
		return false, unsupported(version)
	}
	if caps := params.Meta[metaCapabilities]; len(caps) == 0 || caps[0] != '{' {
		return false, errorf(codeInvalidParams, "falta _meta[%q]", metaCapabilities)
	}
	if got := header.Get("Mcp-Method"); got != req.Method {
		return false, mismatch("Mcp-Method", got, req.Method)
	}
	if req.Method == "tools/call" {
		if got, ok := decodeHeader(header.Get("Mcp-Name")); !ok || got != params.Name {
			return false, mismatch("Mcp-Name", header.Get("Mcp-Name"), params.Name)
		}
	}
	return true, nil
}

func unsupported(version string) *rpcError {
	err := errorf(codeUnsupportedVersion, "versión de protocolo no soportada")
	err.Data = map[string]any{"supported": supportedVersions, "requested": version}
	return err
}

func mismatch(name, got, want string) *rpcError {
	return errorf(codeHeaderMismatch, "la cabecera %s vale %q y el cuerpo %q", name, got, want)
}

func decodeHeader(v string) (string, bool) {
	encoded, ok := strings.CutPrefix(v, "=?base64?")
	if !ok {
		return v, v != ""
	}
	encoded, ok = strings.CutSuffix(encoded, "?=")
	if !ok {
		return v, true
	}
	b, err := base64.StdEncoding.DecodeString(encoded)
	return string(b), err == nil
}

func reply(w http.ResponseWriter, status int, req *request, result map[string]any, rpcErr *rpcError) {
	res := response{JSONRPC: "2.0", Error: rpcErr}
	if req != nil {
		res.ID = req.ID
	}
	if rpcErr == nil {
		res.Result = result
	}
	b, err := json.Marshal(res)
	if err != nil {
		log.Printf("no se pudo codificar la respuesta: %v", err)
		http.Error(w, "error interno", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func strictUnmarshal(data []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(v)
}
