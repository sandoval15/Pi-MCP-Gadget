package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"pi-mcp-gadget/backend"
	"pi-mcp-gadget/mcp"
)

// powerDelay da tiempo a que la respuesta salga por el túnel antes de que caiga la red.
const powerDelay = 5 * time.Second

// Schedule pide a la Pi que se apague ("poweroff") o reinicie ("reboot") en ese momento.
type Schedule func(ctx context.Context, action string, at time.Time) error

// Logind programa la acción en systemd-logind, que contesta en el acto si no hay
// permiso. El permiso lo da deploy/50-pi-mcp.rules.
func Logind(ctx context.Context, action string, at time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "busctl", "--allow-interactive-authorization=no", "call",
		"org.freedesktop.login1", "/org/freedesktop/login1", "org.freedesktop.login1.Manager",
		"ScheduleShutdown", "st", action, strconv.FormatInt(at.UnixMicro(), 10)).CombinedOutput()
	if _, ok := errors.AsType[*exec.ExitError](err); ok {
		return errors.New(strings.TrimSpace(string(out)))
	}
	return err
}

type powerOutput struct {
	Action       string `json:"action"`
	DelaySeconds int    `json:"delay_seconds"`
	Next         string `json:"next"`
}

func PowerOff(client *backend.Client, schedule Schedule) mcp.Tool {
	return powerTool(client, schedule, "poweroff", mcp.Tool{
		Name:  "power_off",
		Title: "Apagar la Pi",
		Description: "Apaga la Raspberry Pi (no la computadora conectada) para poder desconectarla sin dañar su tarjeta SD. " +
			"No se puede volver a encender a distancia: hay que quitarle y ponerle la corriente. " +
			powerWarning,
	}, "La Pi empieza a apagarse en unos segundos. Se puede desconectar cuando su luz verde quede apagada del todo. "+
		"Para encenderla otra vez, hay que quitarle y ponerle la corriente.")
}

func Reboot(client *backend.Client, schedule Schedule) mcp.Tool {
	return powerTool(client, schedule, "reboot", mcp.Tool{
		Name:  "reboot",
		Title: "Reiniciar la Pi",
		Description: "Reinicia la Raspberry Pi (no la computadora conectada). Deja de responder un par de minutos y vuelve sola. " +
			powerWarning,
	}, "La Pi empieza a reiniciarse en unos segundos y tarda un par de minutos en volver a responder. No hay que desconectarla mientras tanto.")
}

const powerWarning = "Mientras tanto desaparecen de la computadora la unidad PI-MCP, la red y el teclado: no la uses si se está " +
	"copiando algo en la unidad o si tiene archivos abiertos. Si hay comandos de exec en marcha se niega, salvo con force."

func powerTool(client *backend.Client, schedule Schedule, action string, tool mcp.Tool, next string) mcp.Tool {
	tool.InputSchema = json.RawMessage(`{
		"type": "object",
		"properties": {
			"force": {"type": "boolean", "description": "seguir aunque se corten comandos de exec en marcha. Por defecto false"}
		},
		"additionalProperties": false
	}`)
	tool.OutputSchema = json.RawMessage(`{
		"type": "object",
		"properties": {
			"action": {"type": "string", "enum": ["poweroff", "reboot"]},
			"delay_seconds": {"type": "integer", "description": "segundos hasta que empieza"},
			"next": {"type": "string", "description": "qué debe saber la persona"}
		},
		"required": ["action", "delay_seconds", "next"]
	}`)
	tool.Annotations = &mcp.Annotations{Destructive: true}
	tool.Run = func(ctx context.Context, args json.RawMessage) (any, error) {
		var in struct {
			Force bool `json:"force"`
		}
		if err := mcp.DecodeArgs(args, &in); err != nil {
			return nil, err
		}
		if n := client.Running(); n > 0 && !in.Force {
			return nil, fmt.Errorf("no se hizo nada: hay comandos de exec en marcha (%d) y se cortarían. Espera a que terminen o repite con force", n)
		}
		if err := schedule(ctx, action, time.Now().Add(powerDelay)); err != nil {
			return nil, fmt.Errorf("la Pi no aceptó la orden (%s): %w", action, err)
		}
		log.Printf("%s pedido por el MCP: empieza en %s", action, powerDelay)
		return powerOutput{Action: action, DelaySeconds: int(powerDelay.Seconds()), Next: next}, nil
	}
	return tool
}
