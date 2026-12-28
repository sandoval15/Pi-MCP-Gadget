// Package backend une al servidor MCP con el programa abierto en la
// computadora. Tiene dos puertas separadas: Local, un socket de la propia Pi por
// el que entran los comandos, y USB, por donde la computadora los recoge y
// devuelve la salida. Por la puerta del USB no se pueden pedir comandos.
package backend

import "time"

const (
	// Claude corta a los 240 s; el plazo vence antes para poder devolver la salida.
	DefaultTimeout = 60 * time.Second
	MaxTimeout     = 225 * time.Second

	// PingEvery es cada cuánto dan señales de vida los dos lados.
	PingEvery = 5 * time.Second

	MaxChunk = 32 << 10
)

// Host es lo que la computadora cuenta de sí misma al conectarse.
type Host struct {
	Hostname string `json:"hostname"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	User     string `json:"user"`
	Shell    string `json:"shell"`
	Cwd      string `json:"cwd"`
}

type Command struct {
	Command        string `json:"command"`
	Cwd            string `json:"cwd,omitempty"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
}

type Result struct {
	ExitCode   int    `json:"exit_code"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	TimedOut   bool   `json:"timed_out"`
	Truncated  bool   `json:"truncated"`
	DurationMS int64  `json:"duration_ms"`
}

// Event es cada línea JSON que la Pi manda a la computadora.
type Event struct {
	Type    string `json:"type"` // session, ping, run o cancel
	Session string `json:"session,omitempty"`
	ID      string `json:"id,omitempty"`
	*Command
}

// Exit cierra un comando. Error se usa cuando no llegó a ejecutarse.
type Exit struct {
	ExitCode int    `json:"exit_code"`
	Error    string `json:"error,omitempty"`
}

// Error es un fallo que se puede contar tal cual a quien pidió el comando.
type Error string

func (e Error) Error() string { return string(e) }

const (
	ErrNoHost       = Error("No hay ninguna computadora conectada: hay que abrir el programa de la unidad PI-MCP en la computadora.")
	ErrDisconnected = Error("La computadora se desconectó antes de terminar. El comando pudo ejecutarse entero, a medias o no empezar.")
	ErrBusy         = Error("Ya hay demasiados comandos en marcha. Espera a que termine alguno.")
	errOccupied     = Error("Ya hay otro programa conectado a la Pi.")
	errNoSession    = Error("La sesión ya no existe. Vuelve a conectar.")
)
