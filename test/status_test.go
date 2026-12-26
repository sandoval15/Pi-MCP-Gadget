package test

import (
	"strings"
	"testing"

	"pi-mcp-gadget/tools"
)

func TestParseMeminfo(t *testing.T) {
	m, err := tools.ParseMeminfo(strings.NewReader("MemTotal:  437000 kB\nMemAvailable: 325000 kB\nHugePages_Total: 0\n"))
	if err != nil || m["MemTotal"] != 437000 || m["MemAvailable"] != 325000 {
		t.Fatalf("%v %v", m, err)
	}
	if _, err := tools.ParseMeminfo(strings.NewReader("basura")); err == nil {
		t.Fatal("aceptó un meminfo sin MemTotal")
	}
}
