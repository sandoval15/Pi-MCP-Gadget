package test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"pi-mcp-gadget/backend"
	"pi-mcp-gadget/mcp"
	"pi-mcp-gadget/tools"
)

func TestPowerSchedulesWithMargin(t *testing.T) {
	client, _ := startBackend(t)
	var actions []string
	var at time.Time
	schedule := func(_ context.Context, action string, when time.Time) error {
		actions, at = append(actions, action), when
		return nil
	}
	for i, tool := range []mcp.Tool{tools.PowerOff(client, schedule), tools.Reboot(client, schedule)} {
		out, err := tool.Run(t.Context(), json.RawMessage(`{}`))
		if err != nil || out == nil {
			t.Fatalf("%s: %v %v", tool.Name, out, err)
		}
		if want := []string{"poweroff", "reboot"}[i]; len(actions) != i+1 || actions[i] != want {
			t.Fatalf("%s pidió %v", tool.Name, actions)
		}
		if left := time.Until(at); left < 3*time.Second {
			t.Errorf("%s: solo quedan %s para que salga la respuesta", tool.Name, left)
		}
		if !json.Valid(tool.InputSchema) || !json.Valid(tool.OutputSchema) || !tool.Annotations.Destructive {
			t.Errorf("%s: mal declarada", tool.Name)
		}
		if _, err := tool.Run(t.Context(), json.RawMessage(`{"otro":1}`)); err == nil || len(actions) != i+1 {
			t.Errorf("%s aceptó un argumento desconocido", tool.Name)
		}
	}
}

func TestPowerReportsRefusal(t *testing.T) {
	client, _ := startBackend(t)
	tool := tools.PowerOff(client, func(context.Context, string, time.Time) error { return errors.New("sin permiso") })
	if _, err := tool.Run(t.Context(), json.RawMessage(`{}`)); err == nil || !strings.Contains(err.Error(), "sin permiso") {
		t.Fatalf("fallo de logind: %v", err)
	}
}

func TestPowerWaitsForRunningCommands(t *testing.T) {
	client, usb := startBackend(t)
	p := connect(t, usb)
	scheduled := 0
	tool := tools.Reboot(client, func(context.Context, string, time.Time) error { scheduled++; return nil })

	got := execAsync(t.Context(), client, backend.Command{Command: "largo"})
	e := p.next("run")
	if _, err := tool.Run(t.Context(), json.RawMessage(`{}`)); err == nil || scheduled != 0 {
		t.Fatalf("con un comando en marcha: %v, %d", err, scheduled)
	}
	if _, err := tool.Run(t.Context(), json.RawMessage(`{"force":true}`)); err != nil || scheduled != 1 {
		t.Fatalf("con force: %v, %d", err, scheduled)
	}
	p.post(e.ID+"/exit", `{"exit_code":0}`)
	<-got
	if _, err := tool.Run(t.Context(), json.RawMessage(`{}`)); err != nil || scheduled != 2 {
		t.Fatalf("al terminar: %v, %d", err, scheduled)
	}
}
