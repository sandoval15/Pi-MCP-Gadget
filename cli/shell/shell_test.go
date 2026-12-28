package shell

import (
	"bytes"
	"context"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRun(t *testing.T) {
	type want struct {
		command, out, err string
		code              int
	}
	cases := []want{
		{"echo 'ñ €'", "ñ €", "", 0},
		{"exit 7", "", "", 7},
	}
	if runtime.GOOS == "windows" {
		cases = append(cases,
			want{"cmd /c exit 5", "", "", 5},
			want{"Get-Item C:\\noexiste", "", "noexiste", 1},
			want{"[Console]::Error.WriteLine('ay') # nota", "", "ay", 0},
		)
	}
	for _, c := range cases {
		c := c
		t.Run(c.command, func(t *testing.T) {
			t.Parallel()
			var out, errs bytes.Buffer
			code, err := Run(context.Background(), c.command, "", &out, &errs)
			if err != nil || code != c.code || strings.TrimSpace(out.String()) != c.out || !strings.Contains(errs.String(), c.err) {
				t.Errorf("código %d, %v\n%q\n%q", code, err, out.String(), errs.String())
			}
		})
	}
}

func TestCancelKillsTheTree(t *testing.T) {
	t.Parallel()
	command := "sh -c 'sleep 30'; echo fin"
	if runtime.GOOS == "windows" {
		command = "ping -n 30 127.0.0.1; 'fin'"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	start := time.Now()
	var out bytes.Buffer
	if _, err := Run(ctx, command, "", &out, &out); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 6*time.Second || strings.Contains(out.String(), "fin") {
		t.Fatalf("tardó %v: %q", took, out.String())
	}
}

func TestMissingFolder(t *testing.T) {
	t.Parallel()
	if _, err := Run(context.Background(), "echo hola", "/no/existe", nil, nil); err == nil {
		t.Fatal("aceptó una carpeta que no existe")
	}
}
