package tools

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"pi-mcp-gadget/mcp"
)

type statusOutput struct {
	Hostname      string   `json:"hostname"`
	Model         string   `json:"model,omitempty"`
	TemperatureC  *float64 `json:"temperature_c,omitempty"`
	RAMTotalMB    uint64   `json:"ram_total_mb"`
	RAMAvailMB    uint64   `json:"ram_available_mb"`
	DiskTotalMB   uint64   `json:"disk_total_mb"`
	DiskFreeMB    uint64   `json:"disk_free_mb"`
	Load1         float64  `json:"load_1min"`
	UptimeSeconds uint64   `json:"uptime_seconds"`
}

func Status() mcp.Tool {
	return mcp.Tool{
		Name:        "status",
		Title:       "Estado de la Pi",
		Description: "Devuelve el estado de la Raspberry Pi: modelo, temperatura, RAM, disco, carga y tiempo encendida. Solo lectura.",
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false}`),
		OutputSchema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"hostname": {"type": "string"},
				"model": {"type": "string", "description": "modelo de la placa"},
				"temperature_c": {"type": "number", "description": "temperatura de la CPU en grados Celsius"},
				"ram_total_mb": {"type": "integer"},
				"ram_available_mb": {"type": "integer"},
				"disk_total_mb": {"type": "integer", "description": "tamaño de la partición raíz"},
				"disk_free_mb": {"type": "integer"},
				"load_1min": {"type": "number"},
				"uptime_seconds": {"type": "integer"}
			},
			"required": ["hostname", "ram_total_mb", "ram_available_mb", "disk_total_mb", "disk_free_mb", "load_1min", "uptime_seconds"]
		}`),
		Annotations: &mcp.Annotations{ReadOnly: true},
		Run: func(_ context.Context, args json.RawMessage) (any, error) {
			if err := mcp.DecodeArgs(args, &struct{}{}); err != nil {
				return nil, err
			}
			return readStatus()
		},
	}
}

func readStatus() (*statusOutput, error) {
	var out statusOutput
	var err error
	if out.Hostname, err = os.Hostname(); err != nil {
		return nil, fmt.Errorf("no se pudo leer el nombre del equipo: %w", err)
	}

	// Fuera de la placa real estos dos ficheros no existen y se omiten.
	if b, err := os.ReadFile("/proc/device-tree/model"); err == nil {
		out.Model = strings.TrimRight(string(b), "\x00\n")
	}
	if milli, err := firstFloat("/sys/class/thermal/thermal_zone0/temp"); err == nil {
		c := milli / 1000
		out.TemperatureC = &c
	}

	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer la memoria: %w", err)
	}
	defer f.Close()
	mem, err := ParseMeminfo(f)
	if err != nil {
		return nil, err
	}
	out.RAMTotalMB = mem["MemTotal"] / 1024
	out.RAMAvailMB = mem["MemAvailable"] / 1024

	if out.DiskTotalMB, out.DiskFreeMB, err = diskMB("/"); err != nil {
		return nil, fmt.Errorf("no se pudo leer el disco: %w", err)
	}
	if out.Load1, err = firstFloat("/proc/loadavg"); err != nil {
		return nil, fmt.Errorf("no se pudo leer la carga: %w", err)
	}
	uptime, err := firstFloat("/proc/uptime")
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer el tiempo encendida: %w", err)
	}
	out.UptimeSeconds = uint64(uptime)
	return &out, nil
}

// ParseMeminfo devuelve los valores de /proc/meminfo en kB.
func ParseMeminfo(r io.Reader) (map[string]uint64, error) {
	m := map[string]uint64{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		key, rest, ok := strings.Cut(sc.Text(), ":")
		fields := strings.Fields(rest)
		if !ok || len(fields) == 0 {
			continue
		}
		if v, err := strconv.ParseUint(fields[0], 10, 64); err == nil {
			m[key] = v
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if m["MemTotal"] == 0 {
		return nil, errors.New("meminfo sin MemTotal")
	}
	return m, nil
}

func firstFloat(path string) (float64, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	fields := strings.Fields(string(b))
	if len(fields) == 0 {
		return 0, fmt.Errorf("%s está vacío", path)
	}
	return strconv.ParseFloat(fields[0], 64)
}
