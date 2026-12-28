// build compila los programas de la unidad: go1.20.14 run ./build
package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func main() {
	for _, t := range []struct{ file, goos, goarch string }{
		{"PI-MCP.exe", "windows", "386"},
		{"pi-mcp-linux", "linux", "386"},
		{"pi-mcp-linux-arm64", "linux", "arm64"},
	} {
		if err := build(filepath.Join("dist", t.file), t.goos, t.goarch); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", t.file, err)
			os.Exit(1)
		}
		fmt.Println("dist/" + t.file)
	}
}

func build(out, goos, goarch string) error {
	// Con un Go más nuevo compilaría igual, pero no arrancaría en Server 2012.
	if v := runtime.Version(); v[:6] != "go1.20" {
		return fmt.Errorf("compila con Go 1.20, no con %s", v)
	}
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-trimpath", "-ldflags", "-s -w", "-o", out, ".")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOTOOLCHAIN=local", "GOOS="+goos, "GOARCH="+goarch)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil || goos != "windows" {
		return err
	}
	return runFromSwap(out)
}

// runFromSwap marca el .exe para que Windows lo copie entero a memoria al
// abrirlo desde una unidad extraíble. Sin esto, si se quita el cable, el
// programa se cae en cuanto necesita una parte que aún no había leído.
func runFromSwap(path string) error {
	const removableRunFromSwap = 0x0400
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	pe := int(binary.LittleEndian.Uint32(b[0x3c:]))
	if string(b[pe:pe+4]) != "PE\x00\x00" {
		return fmt.Errorf("no es un ejecutable de Windows")
	}
	flags := b[pe+4+18:]
	binary.LittleEndian.PutUint16(flags, binary.LittleEndian.Uint16(flags)|removableRunFromSwap)
	return os.WriteFile(path, b, 0o755)
}
