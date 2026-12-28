package test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"pi-mcp-gadget/wifi"
)

const (
	homeUUID = "04478549-3c8d-3341-a737-00d91c21a48d"
	newUUID  = "11111111-2222-3333-4444-555555555555"
)

// fakeNmcli imita la salida de nmcli 1.52 y anota lo que se le pide.
type fakeNmcli struct {
	calls  []string
	stdin  string
	upFail string
	added  string
}

func (f *fakeNmcli) run(_ context.Context, stdin string, args ...string) (string, error) {
	call := strings.Join(args, " ")
	f.calls = append(f.calls, call)
	switch {
	case strings.Contains(call, "device wifi list"):
		return "*:Casa 2.4G:65:WPA1 WPA2\n :Cafe\\: centro:80:\n ::50:WPA2\n :Casa 2.4G:70:WPA1 WPA2\n :Oficina:30:WPA2 802.1X\n :Nueva:20:WPA3\n", nil
	case strings.Contains(call, "UUID,TYPE,ACTIVE"):
		out := homeUUID + ":802-11-wireless:yes\naaaa:loopback:yes\n"
		if f.added != "" {
			out += newUUID + ":802-11-wireless:no\n"
		}
		return out, nil
	case strings.Contains(call, "connection.uuid,802-11-wireless.ssid"):
		out := "connection.uuid:" + homeUUID + "\n802-11-wireless.ssid:Casa 2.4G\n"
		if f.added != "" {
			out += "\nconnection.uuid:" + newUUID + "\n802-11-wireless.ssid:" + strings.ReplaceAll(f.added, ":", "\\:") + "\n"
		}
		return out, nil
	case strings.HasPrefix(call, "connection add"):
		f.added = args[slices.Index(args, "ssid")+1]
		return "Connection 'x' (" + newUUID + ") successfully added.\n", nil
	case strings.HasPrefix(call, "connection edit"):
		f.stdin = stdin
		return "Connection 'x' (" + newUUID + ") successfully updated.\n", nil
	case strings.Contains(call, "connection up uuid "+newUUID) && f.upFail != "":
		return f.upFail, &wifi.ExitError{Code: 4, Output: f.upFail}
	}
	return "", nil
}

func (f *fakeNmcli) called(prefix string) bool {
	return slices.ContainsFunc(f.calls, func(c string) bool { return strings.Contains(c, prefix) })
}

func TestScan(t *testing.T) {
	networks, err := wifi.NewManager((&fakeNmcli{}).run, "wlan0").Scan(t.Context(), true)
	if err != nil {
		t.Fatal(err)
	}
	want := []wifi.Network{
		{SSID: "Cafe: centro", Signal: 80, Supported: true},
		{SSID: "Casa 2.4G", Signal: 70, Secure: true, Supported: true, InUse: true},
		{SSID: "Oficina", Signal: 30, Secure: true},
		{SSID: "Nueva", Signal: 20, Secure: true},
	}
	if !slices.Equal(networks, want) {
		t.Errorf("got  %+v\nwant %+v", networks, want)
	}
}

func TestConnectHidesPassword(t *testing.T) {
	f := &fakeNmcli{}
	if err := wifi.NewManager(f.run, "wlan0").Connect(t.Context(), wifi.Request{SSID: "IEEE", Password: "password"}); err != nil {
		t.Fatal(err)
	}
	// Vector de prueba de IEEE 802.11i para WPA2.
	if !strings.Contains(f.stdin, "psk f42c6fc52df0ebef9ebb4b90b38a5f902e83fe1b135a70e23aed762e9710a12e\n") {
		t.Errorf("clave derivada incorrecta: %q", f.stdin)
	}
	for _, call := range f.calls {
		if strings.Contains(call, "f42c6fc5") || strings.Contains(call, " password") {
			t.Errorf("la clave quedó en los argumentos: %s", call)
		}
	}
	if !f.called("modify " + newUUID + " connection.autoconnect yes") {
		t.Error("la red nueva no se conecta sola")
	}
	if f.called("delete") {
		t.Error("borró una red de otro nombre")
	}
}

func TestFailedConnectRestores(t *testing.T) {
	f := &fakeNmcli{upFail: "Error: Connection activation failed: Secrets were required, but not provided."}
	err := wifi.NewManager(f.run, "wlan0").Connect(t.Context(), wifi.Request{SSID: "Casa 2.4G", Password: "equivocada"})
	var shown wifi.Error
	if !errors.As(err, &shown) || !strings.Contains(err.Error(), "contraseña") {
		t.Errorf("err=%v", err)
	}
	if !f.called("delete uuid "+newUUID) || !f.called("up uuid "+homeUUID) {
		t.Errorf("no volvió a la red anterior: %q", f.calls)
	}
	if f.called("delete uuid " + homeUUID) {
		t.Error("borró la red que funcionaba")
	}
}

func TestConnectReplacesSameNetwork(t *testing.T) {
	f := &fakeNmcli{}
	if err := wifi.NewManager(f.run, "wlan0").Connect(t.Context(), wifi.Request{SSID: "Casa 2.4G", Password: "clave nueva"}); err != nil {
		t.Fatal(err)
	}
	if !f.called("delete uuid " + homeUUID) {
		t.Error("dejó duplicada la red anterior")
	}
}

func TestSaveAndForgetProtectActive(t *testing.T) {
	f := &fakeNmcli{}
	m := wifi.NewManager(f.run, "wlan0")
	if err := m.Save(t.Context(), wifi.Request{SSID: "Casa 2.4G", Password: "otra clave"}); err == nil {
		t.Error("cambió la red en uso sin probarla")
	}
	if err := m.Forget(t.Context(), homeUUID); err == nil {
		t.Error("olvidó la red en uso")
	}
	if f.called("delete") || f.called("add") {
		t.Errorf("tocó la red en uso: %q", f.calls)
	}
}

func TestValidate(t *testing.T) {
	for r, ok := range map[wifi.Request]bool{
		{SSID: "a"}: true, {SSID: "a", Password: "12345678"}: true,
		{}: false, {SSID: "a", Password: "corta"}: false, {SSID: "a\nsave"}: false,
		{SSID: strings.Repeat("a", 33)}: false, {SSID: "a", Password: strings.Repeat("a", 64)}: false,
	} {
		if err := r.Validate(); (err == nil) != ok {
			t.Errorf("%+v: err=%v", r, err)
		}
	}
}
