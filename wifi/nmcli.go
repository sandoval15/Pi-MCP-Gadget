package wifi

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Runner ejecuta nmcli. Las claves van por stdin: los argumentos los ve
// cualquier usuario de la Pi en /proc.
type Runner func(ctx context.Context, stdin string, args ...string) (string, error)

// ExitError es un fallo de nmcli con su código de salida.
type ExitError struct {
	Code   int
	Output string
}

func (e *ExitError) Error() string {
	return fmt.Sprintf("nmcli terminó con código %d", e.Code)
}

func Nmcli(ctx context.Context, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "nmcli", args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C.UTF-8", "TERM=dumb")
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return string(out), &ExitError{Code: exit.ExitCode(), Output: string(out)}
	}
	return string(out), err
}

// splitTerse separa una línea de "nmcli -t", que escapa ":" y "\" con "\".
func splitTerse(line string) []string {
	var fields []string
	var field strings.Builder
	escaped := false
	for _, r := range line {
		switch {
		case escaped:
			field.WriteRune(r)
			escaped = false
		case r == '\\':
			escaped = true
		case r == ':':
			fields = append(fields, field.String())
			field.Reset()
		default:
			field.WriteRune(r)
		}
	}
	return append(fields, field.String())
}

func lines(out string) []string {
	return strings.Split(strings.ReplaceAll(strings.TrimRight(out, "\n"), "\r", ""), "\n")
}
