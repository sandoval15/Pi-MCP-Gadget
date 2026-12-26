package config

import (
	"fmt"
	"net"
	"os"
	"strings"
)

const minTokenLen = 32

func LoadToken(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("no se pudo leer el token: %w", err)
	}
	token := strings.TrimSpace(string(b))
	if len(token) < minTokenLen {
		return "", fmt.Errorf("el token de %s debe tener al menos %d caracteres", path, minTokenLen)
	}
	return token, nil
}

func CheckLoopback(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("dirección inválida %q: %w", addr, err)
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("%q no es localhost: usa 127.0.0.1 y publica con el túnel", addr)
	}
	return nil
}
