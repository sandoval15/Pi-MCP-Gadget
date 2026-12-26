package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
)

const modernVersion = "2026-07-28"

// Las versiones legacy negocian con initialize; la moderna declara versión y
// capacidades en el _meta de cada petición y no guarda estado.
var legacyVersions = []string{"2025-11-25", "2025-06-18"}

var supportedVersions = append([]string{modernVersion}, legacyVersions...)

type Tool struct {
	Name         string          `json:"name"`
	Title        string          `json:"title,omitempty"`
	Description  string          `json:"description"`
	InputSchema  json.RawMessage `json:"inputSchema"`
	OutputSchema json.RawMessage `json:"outputSchema,omitempty"`
	Annotations  *Annotations    `json:"annotations,omitempty"`

	// Run recibe siempre un objeto JSON. Su error llega al modelo como resultado
	// con isError, para que pueda corregirse.
	Run func(ctx context.Context, args json.RawMessage) (any, error) `json:"-"`
}

type Annotations struct {
	ReadOnly    bool `json:"readOnlyHint"`
	Destructive bool `json:"destructiveHint"`
}

type Server struct {
	name, version string
	tools         []Tool
}

func NewServer(name, version string) *Server {
	return &Server{name: name, version: version, tools: []Tool{}}
}

func (s *Server) AddTool(t Tool) {
	if s.find(t.Name) != nil {
		panic("herramienta repetida: " + t.Name)
	}
	s.tools = append(s.tools, t)
}

func (s *Server) find(name string) *Tool {
	i := slices.IndexFunc(s.tools, func(t Tool) bool { return t.Name == name })
	if i < 0 {
		return nil
	}
	return &s.tools[i]
}

func (s *Server) info() map[string]any {
	return map[string]any{"name": s.name, "version": s.version}
}

func capabilities() map[string]any {
	return map[string]any{"tools": map[string]any{}}
}

func (s *Server) handleModern(ctx context.Context, req *request) (map[string]any, *rpcError) {
	var result map[string]any
	var rpcErr *rpcError
	switch req.Method {
	case "server/discover":
		result = map[string]any{
			"supportedVersions": supportedVersions,
			"capabilities":      capabilities(),
		}
		cacheable(result)
	case "tools/list":
		result = map[string]any{"tools": s.tools}
		cacheable(result)
	case "tools/call":
		result, rpcErr = s.call(ctx, req.Params)
	default:
		rpcErr = errorf(codeMethodNotFound, "método no soportado: %s", req.Method)
	}
	if rpcErr != nil {
		return nil, rpcErr
	}
	result["resultType"] = "complete"
	result["_meta"] = map[string]any{metaServerInfo: s.info()}
	return result, nil
}

func cacheable(result map[string]any) {
	result["ttlMs"] = 60_000
	result["cacheScope"] = "private"
}

func (s *Server) handleLegacy(ctx context.Context, req *request) (map[string]any, *rpcError) {
	switch req.Method {
	case "initialize":
		return s.initialize(req.Params)
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": s.tools}, nil
	case "tools/call":
		return s.call(ctx, req.Params)
	}
	return nil, errorf(codeMethodNotFound, "método no soportado: %s", req.Method)
}

func (s *Server) initialize(params json.RawMessage) (map[string]any, *rpcError) {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.ProtocolVersion == "" {
		return nil, errorf(codeInvalidParams, "initialize necesita protocolVersion")
	}
	version := p.ProtocolVersion
	if !slices.Contains(legacyVersions, version) {
		version = legacyVersions[0]
	}
	return map[string]any{
		"protocolVersion": version,
		"capabilities":    capabilities(),
		"serverInfo":      s.info(),
	}, nil
}

func (s *Server) call(ctx context.Context, params json.RawMessage) (map[string]any, *rpcError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, errorf(codeInvalidParams, "parámetros de tools/call inválidos")
	}
	tool := s.find(p.Name)
	if tool == nil {
		return nil, errorf(codeInvalidParams, "herramienta desconocida: %q", p.Name)
	}
	if len(p.Arguments) == 0 || string(p.Arguments) == "null" {
		p.Arguments = json.RawMessage("{}")
	}
	if p.Arguments[0] != '{' {
		return nil, errorf(codeInvalidParams, "arguments debe ser un objeto")
	}

	out, err := tool.Run(ctx, p.Arguments)
	if err != nil {
		return map[string]any{"content": text(err.Error()), "isError": true}, nil
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, errorf(codeInternal, "no se pudo codificar el resultado de %s", p.Name)
	}
	return map[string]any{
		"content":           text(string(b)),
		"structuredContent": json.RawMessage(b),
		"isError":           false,
	}, nil
}

func text(s string) []map[string]any {
	return []map[string]any{{"type": "text", "text": s}}
}

// DecodeArgs rechaza los campos que la herramienta no declara.
func DecodeArgs(args json.RawMessage, v any) error {
	if err := strictUnmarshal(args, v); err != nil {
		return fmt.Errorf("argumentos inválidos: %w", err)
	}
	return nil
}
