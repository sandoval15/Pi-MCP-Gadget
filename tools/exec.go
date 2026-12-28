package tools

import (
	"context"
	"encoding/json"

	"pi-mcp-gadget/backend"
	"pi-mcp-gadget/mcp"
)

// Exec ejecuta en la computadora conectada por USB, nunca en la Pi.
func Exec(client *backend.Client) mcp.Tool {
	return mcp.Tool{
		Name:  "exec",
		Title: "Ejecutar en la computadora",
		Description: "Ejecuta un comando en la computadora conectada por USB a la Pi (no en la Pi) y devuelve su salida. " +
			"Usa antes pc_status para saber qué sistema y qué shell tiene. Cada llamada es un proceso nuevo, sin entrada " +
			"interactiva: no se conservan la carpeta ni las variables. La persona puede tener que aprobar el comando en su " +
			"computadora, y esa espera cuenta en el plazo.",
		InputSchema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"command": {"type": "string", "description": "comando, en la sintaxis del shell que indica pc_status"},
				"cwd": {"type": "string", "description": "carpeta donde se ejecuta; por defecto, la que indica pc_status"},
				"timeout_seconds": {"type": "integer", "minimum": 1, "maximum": 225, "description": "plazo; al vencer se mata el comando. Por defecto 60"}
			},
			"required": ["command"],
			"additionalProperties": false
		}`),
		OutputSchema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"exit_code": {"type": "integer", "description": "-1 si se mató por el plazo"},
				"stdout": {"type": "string"},
				"stderr": {"type": "string"},
				"timed_out": {"type": "boolean"},
				"truncated": {"type": "boolean", "description": "se omitió la parte central de una salida larga"},
				"duration_ms": {"type": "integer"}
			},
			"required": ["exit_code", "stdout", "stderr", "timed_out", "truncated", "duration_ms"]
		}`),
		Annotations: &mcp.Annotations{Destructive: true},
		Run: func(ctx context.Context, args json.RawMessage) (any, error) {
			var cmd backend.Command
			if err := mcp.DecodeArgs(args, &cmd); err != nil {
				return nil, err
			}
			return client.Exec(ctx, cmd)
		},
	}
}

type pcStatus struct {
	Connected bool          `json:"connected"`
	Host      *backend.Host `json:"host,omitempty"`
}

func PCStatus(client *backend.Client) mcp.Tool {
	return mcp.Tool{
		Name:        "pc_status",
		Title:       "Computadora conectada",
		Description: "Dice si hay una computadora lista para recibir comandos con exec y cuál es su sistema, su shell, su usuario y su carpeta. Solo lectura.",
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false}`),
		OutputSchema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"connected": {"type": "boolean"},
				"host": {
					"type": "object",
					"properties": {
						"hostname": {"type": "string"},
						"os": {"type": "string"},
						"arch": {"type": "string"},
						"user": {"type": "string"},
						"shell": {"type": "string"},
						"cwd": {"type": "string"}
					}
				}
			},
			"required": ["connected"]
		}`),
		Annotations: &mcp.Annotations{ReadOnly: true},
		Run: func(ctx context.Context, args json.RawMessage) (any, error) {
			if err := mcp.DecodeArgs(args, &struct{}{}); err != nil {
				return nil, err
			}
			host, err := client.Host(ctx)
			if err != nil {
				return nil, err
			}
			return pcStatus{Connected: host != nil, Host: host}, nil
		},
	}
}
