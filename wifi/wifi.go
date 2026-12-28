// Package wifi lista, guarda y cambia las redes WiFi mediante NetworkManager.
package wifi

import (
	"context"
	"crypto/pbkdf2"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Network struct {
	SSID      string `json:"ssid"`
	Signal    int    `json:"signal"`
	Secure    bool   `json:"secure"`
	Supported bool   `json:"supported"`
	InUse     bool   `json:"inUse"`
}

type Profile struct {
	UUID   string `json:"uuid"`
	SSID   string `json:"ssid"`
	Active bool   `json:"active"`
}

type Request struct {
	SSID     string `json:"ssid"`
	Password string `json:"password"`
	Hidden   bool   `json:"hidden"`
}

// Error lleva un mensaje que se puede mostrar tal cual en la página.
type Error string

func (e Error) Error() string { return string(e) }

type Manager struct {
	run   Runner
	iface string
	mu    sync.Mutex // un cambio de red cada vez
}

func NewManager(run Runner, iface string) *Manager {
	return &Manager{run: run, iface: iface}
}

// Scan devuelve las redes visibles, la más fuerte primero y sin repetir nombre.
func (m *Manager) Scan(ctx context.Context, rescan bool) ([]Network, error) {
	mode := "no"
	if rescan {
		mode = "yes"
	}
	out, err := m.run(ctx, "", "-t", "-f", "IN-USE,SSID,SIGNAL,SECURITY", "device", "wifi", "list", "ifname", m.iface, "--rescan", mode)
	if err != nil {
		return nil, err
	}
	networks := []Network{}
	for _, line := range lines(out) {
		f := splitTerse(line)
		if len(f) != 4 || f[1] == "" {
			continue
		}
		signal, _ := strconv.Atoi(f[2])
		n := Network{SSID: f[1], Signal: signal, InUse: f[0] == "*", Secure: f[3] != "" && f[3] != "--", Supported: supported(f[3])}
		i := slices.IndexFunc(networks, func(o Network) bool { return o.SSID == n.SSID })
		if i < 0 {
			networks = append(networks, n)
			continue
		}
		networks[i].Signal = max(networks[i].Signal, n.Signal)
		networks[i].InUse = networks[i].InUse || n.InUse
	}
	slices.SortStableFunc(networks, func(a, b Network) int { return b.Signal - a.Signal })
	return networks, nil
}

// supported descarta WEP, las de empresa y las que solo aceptan WPA3.
func supported(security string) bool {
	if strings.Contains(security, "802.1X") {
		return false
	}
	return security == "" || security == "--" || strings.Contains(security, "WPA1") || strings.Contains(security, "WPA2")
}

// Profiles devuelve las redes guardadas.
func (m *Manager) Profiles(ctx context.Context) ([]Profile, error) {
	out, err := m.run(ctx, "", "-t", "-f", "UUID,TYPE,ACTIVE", "connection", "show")
	if err != nil {
		return nil, err
	}
	profiles := []Profile{}
	args := []string{"-t", "-f", "connection.uuid,802-11-wireless.ssid", "connection", "show"}
	for _, line := range lines(out) {
		if f := splitTerse(line); len(f) == 3 && f[1] == "802-11-wireless" {
			profiles = append(profiles, Profile{UUID: f[0], Active: f[2] == "yes"})
			args = append(args, f[0])
		}
	}
	if len(profiles) == 0 {
		return profiles, nil
	}
	if out, err = m.run(ctx, "", args...); err != nil {
		return nil, err
	}
	uuid := ""
	for _, line := range lines(out) {
		key, value, _ := strings.Cut(line, ":")
		switch key {
		case "connection.uuid":
			uuid = value
		case "802-11-wireless.ssid":
			i := slices.IndexFunc(profiles, func(p Profile) bool { return p.UUID == uuid })
			if i >= 0 {
				profiles[i].SSID = strings.Join(splitTerse(value), ":")
			}
		}
	}
	return profiles, nil
}

// Save guarda una red sin conectarse, para cuando esté al alcance.
func (m *Manager) Save(ctx context.Context, r Request) error {
	if err := r.Validate(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	old, err := m.withSSID(ctx, r.SSID)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(old, func(p Profile) bool { return p.Active }) {
		return Error("La Pi está conectada a esa red. Para cambiarle la contraseña, usa Conectar.")
	}
	uuid, err := m.add(ctx, r)
	if err != nil {
		return err
	}
	return m.keep(ctx, uuid, old)
}

// Connect cambia de red. Sin contraseña usa la guardada. La red nueva solo
// sustituye a la guardada si conecta; si falla, vuelve a la anterior.
func (m *Manager) Connect(ctx context.Context, r Request) error {
	if err := r.Validate(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	profiles, err := m.Profiles(ctx)
	if err != nil {
		return err
	}
	var previous string
	var old []Profile
	for _, p := range profiles {
		if p.Active {
			previous = p.UUID
		}
		if p.SSID == r.SSID {
			old = append(old, p)
		}
	}

	if r.Password == "" && len(old) > 0 {
		if err := m.up(ctx, old[0].UUID); err != nil {
			m.restore(ctx, previous)
			return err
		}
		return nil
	}

	uuid, err := m.add(ctx, r)
	if err != nil {
		return err
	}
	if err := m.up(ctx, uuid); err != nil {
		m.delete(ctx, uuid)
		m.restore(ctx, previous)
		return err
	}
	return m.keep(ctx, uuid, old)
}

// Forget borra una red guardada, salvo la que está en uso.
func (m *Manager) Forget(ctx context.Context, uuid string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	profiles, err := m.Profiles(ctx)
	if err != nil {
		return err
	}
	for _, p := range profiles {
		if p.UUID != uuid {
			continue
		}
		if p.Active {
			return Error("La Pi está usando esa red. Conéctala a otra antes de olvidarla.")
		}
		return m.delete(ctx, uuid)
	}
	return Error("Esa red ya no está guardada.")
}

// Validate comprueba los límites de WPA2 y que nada rompa el editor de nmcli.
func (r Request) Validate() error {
	if len(r.SSID) == 0 || len(r.SSID) > 32 {
		return Error("El nombre de la red debe tener entre 1 y 32 caracteres.")
	}
	if strings.ContainsFunc(r.SSID, func(c rune) bool { return c < 32 || c == 127 }) {
		return Error("El nombre de la red tiene caracteres no válidos.")
	}
	if r.Password != "" && (len(r.Password) < 8 || len(r.Password) > 63) {
		return Error("La contraseña del WiFi debe tener entre 8 y 63 caracteres.")
	}
	return nil
}

var uuidPattern = regexp.MustCompile(`\(([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})\)`)

// add crea el perfil con la conexión automática apagada: keep la enciende.
func (m *Manager) add(ctx context.Context, r Request) (string, error) {
	args := []string{"connection", "add", "type", "wifi", "ifname", m.iface, "con-name", r.SSID, "ssid", r.SSID, "connection.autoconnect", "no"}
	if r.Hidden {
		args = append(args, "802-11-wireless.hidden", "yes")
	}
	if r.Password != "" {
		// Con la clave ya derivada no hay SAE, que necesita la original.
		args = append(args, "802-11-wireless-security.key-mgmt", "wpa-psk", "802-11-wireless-security.pmf", "disable")
	}
	out, err := m.run(ctx, "", args...)
	if err != nil {
		return "", fmt.Errorf("crear la red: %w", err)
	}
	match := uuidPattern.FindStringSubmatch(out)
	if match == nil {
		return "", errors.New("nmcli no devolvió el identificador de la red")
	}
	uuid := match[1]
	if r.Password == "" {
		return uuid, nil
	}

	psk, err := pskHex(r.SSID, r.Password)
	if err == nil {
		out, err = m.run(ctx, "set 802-11-wireless-security.psk "+psk+"\nsave persistent\nquit\n", "connection", "edit", uuid)
	}
	if err == nil && !strings.Contains(out, "successfully updated") {
		err = errors.New("nmcli no confirmó el cambio")
	}
	if err != nil {
		m.delete(ctx, uuid)
		return "", fmt.Errorf("guardar la contraseña: %w", err)
	}
	return uuid, nil
}

func pskHex(ssid, password string) (string, error) {
	key, err := pbkdf2.Key(sha1.New, password, []byte(ssid), 4096, 32)
	return hex.EncodeToString(key), err
}

// keep activa la conexión automática y borra los perfiles a los que sustituye.
// La red nueva ya sirve, así que un fallo al borrar solo va al registro.
func (m *Manager) keep(ctx context.Context, uuid string, old []Profile) error {
	if _, err := m.run(ctx, "", "connection", "modify", uuid, "connection.autoconnect", "yes"); err != nil {
		return fmt.Errorf("activar la conexión automática: %w", err)
	}
	for _, p := range old {
		if err := m.delete(ctx, p.UUID); err != nil {
			log.Printf("quedó duplicada %s: %v", p.UUID, err)
		}
	}
	return nil
}

func (m *Manager) withSSID(ctx context.Context, ssid string) ([]Profile, error) {
	profiles, err := m.Profiles(ctx)
	return slices.DeleteFunc(profiles, func(p Profile) bool { return p.SSID != ssid }), err
}

func (m *Manager) up(ctx context.Context, uuid string) error {
	_, err := m.run(ctx, "", "-w", "45", "connection", "up", "uuid", uuid, "ifname", m.iface)
	var exit *ExitError
	if !errors.As(err, &exit) {
		return err
	}
	switch {
	case strings.Contains(exit.Output, "Secrets were required"):
		return Error("La contraseña no es correcta.")
	case strings.Contains(exit.Output, "could not be found"):
		return Error("La Pi no encuentra esa red. Solo ve las de 2,4 GHz.")
	case strings.Contains(exit.Output, "IP configuration"):
		return Error("La red aceptó a la Pi, pero no le dio una dirección IP.")
	case exit.Code == 3:
		return Error("La red tardó demasiado en responder.")
	}
	return Error("No se pudo conectar. Revisa la contraseña y que la red sea de 2,4 GHz.")
}

// restore vuelve a la red anterior aunque se haya agotado el plazo del cambio.
func (m *Manager) restore(ctx context.Context, uuid string) {
	if uuid == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	m.up(ctx, uuid)
}

func (m *Manager) delete(ctx context.Context, uuid string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 45*time.Second)
	defer cancel()
	if _, err := m.run(ctx, "", "-w", "40", "connection", "delete", "uuid", uuid); err != nil {
		return fmt.Errorf("borrar la red: %w", err)
	}
	return nil
}
