package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
)

const (
	codeParse              = -32700
	codeInvalidRequest     = -32600
	codeMethodNotFound     = -32601
	codeInvalidParams      = -32602
	codeInternal           = -32603
	codeHeaderMismatch     = -32020
	codeUnsupportedVersion = -32022
)

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func errorf(code int, format string, args ...any) *rpcError {
	return &rpcError{Code: code, Message: fmt.Sprintf(format, args...)}
}

func (r *request) isNotification() bool { return len(r.ID) == 0 }

func parseRequest(body []byte) (*request, *rpcError) {
	if !json.Valid(body) {
		return nil, errorf(codeParse, "el cuerpo no es JSON válido")
	}
	var req request
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, errorf(codeInvalidRequest, "se esperaba un único mensaje JSON-RPC")
	}
	if len(req.ID) > 0 && !validID(req.ID) {
		return nil, errorf(codeInvalidRequest, "el id debe ser una cadena o un entero")
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		return &req, errorf(codeInvalidRequest, "faltan jsonrpc \"2.0\" o method")
	}
	return &req, nil
}

func validID(id json.RawMessage) bool {
	return id[0] == '"' || id[0] != 'n' && id[0] != 't' && id[0] != 'f' && !bytes.ContainsAny(id, "{[.eE")
}
