package test

import (
	"os"
	"path/filepath"
	"testing"

	"pi-mcp-gadget/config"
)

func TestLoadToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	for content, want := range map[string]string{token + "\n": token, "corto\n": "", "": ""} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := config.LoadToken(path); got != want || (err == nil) != (want != "") {
			t.Errorf("%q: got=%q err=%v", content, got, err)
		}
	}
}

func TestCheckLoopback(t *testing.T) {
	for addr, ok := range map[string]bool{
		"127.0.0.1:8080": true, "[::1]:8080": true,
		"0.0.0.0:8080": false, ":8080": false, "192.168.1.5:8080": false, "127.0.0.1": false,
	} {
		if err := config.CheckLoopback(addr); (err == nil) != ok {
			t.Errorf("%s: err=%v", addr, err)
		}
	}
}
