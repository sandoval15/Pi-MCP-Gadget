package shell

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const createNoWindow = 0x08000000

// build prepara PowerShell. Pide la salida en UTF-8 y añade al final el código
// del último programa, que con -Command se quedaría en 0 o 1.
func build(command string) *exec.Cmd {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		"[Console]::OutputEncoding = New-Object Text.UTF8Encoding $false\n"+command+
			"\nif (-not $?) { if ($LASTEXITCODE) { exit $LASTEXITCODE } else { exit 1 } }")
	// Consola propia y oculta: en la nuestra pisaría la pantalla y su página de códigos.
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return cmd
}

// tree es un objeto de trabajo de Windows: agrupa el proceso y sus hijos, y al
// cerrarse los mata, también si este programa se cierra de golpe.
type tree struct {
	job windows.Handle
	pid int
}

func start(cmd *exec.Cmd) (*tree, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err := cmd.Start(); err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	t := &tree{job: job, pid: cmd.Process.Pid}
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(t.pid))
	if err == nil {
		err = windows.AssignProcessToJobObject(job, process)
		windows.CloseHandle(process)
	}
	if err != nil {
		// Antes de Windows 8 un proceso no puede estar en dos trabajos.
		windows.CloseHandle(job)
		t.job = 0
	}
	return t, nil
}

func (t *tree) kill() {
	if t.job != 0 {
		windows.TerminateJobObject(t.job, 1)
		return
	}
	cmd := exec.Command("taskkill.exe", "/T", "/F", "/PID", strconv.Itoa(t.pid))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	cmd.Run()
}

// close suelta el trabajo. Lo que un comando dejara abierto a propósito, como
// un programa con ventana, sigue vivo: solo se mata si se cancela.
func (t *tree) close() {
	if t.job == 0 {
		return
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	windows.SetInformationJobObject(t.job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	windows.CloseHandle(t.job)
}

// Name dice qué shell es, con su versión: en Server 2012 es bastante más viejo.
func Name() string {
	for _, engine := range []string{"3", "1"} {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\PowerShell\`+engine+`\PowerShellEngine`, registry.QUERY_VALUE|registry.WOW64_64KEY)
		if err != nil {
			continue
		}
		version, _, err := key.GetStringValue("PowerShellVersion")
		key.Close()
		if err == nil {
			return "Windows PowerShell " + version
		}
	}
	return "Windows PowerShell"
}

func System() string {
	v := windows.RtlGetVersion()
	return "windows " + strconv.Itoa(int(v.MajorVersion)) + "." + strconv.Itoa(int(v.MinorVersion)) + "." + strconv.Itoa(int(v.BuildNumber))
}

// Arch es la del sistema: este programa es de 32 bits en todos.
func Arch() string {
	for _, name := range []string{"PROCESSOR_ARCHITEW6432", "PROCESSOR_ARCHITECTURE"} {
		if arch := os.Getenv(name); arch != "" {
			return arch
		}
	}
	return "x86"
}

func Admin() bool { return windows.GetCurrentProcessToken().IsElevated() }
