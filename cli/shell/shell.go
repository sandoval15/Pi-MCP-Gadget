// Package shell ejecuta un comando en el shell del sistema y sabe matarlo con
// todos los procesos que haya abierto.
package shell

import (
	"context"
	"io"
	"time"
)

// Run espera a que termine el comando o a que se cancele ctx. Solo devuelve
// error si no llegó a empezar.
func Run(ctx context.Context, command, cwd string, stdout, stderr io.Writer) (int, error) {
	cmd := build(command)
	cmd.Dir = cwd
	cmd.Stdout, cmd.Stderr = stdout, stderr
	// Un nieto que siga vivo puede retener la salida: no se le espera más.
	cmd.WaitDelay = 2 * time.Second
	tree, err := start(cmd)
	if err != nil {
		return -1, err
	}
	defer tree.close()

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			tree.kill()
		case <-done:
		}
	}()
	cmd.Wait()
	return cmd.ProcessState.ExitCode(), nil
}
