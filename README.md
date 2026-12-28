# Pi MCP Gadget

Una **Raspberry Pi Zero W** que conecta un servicio de IA con cualquier computadora por un cable USB. La Pi lleva un
servidor MCP al que el servicio llega por internet; al enchufarla, la computadora ve un adaptador de red, una memoria
USB y un teclado. En la memoria va un programa que, al abrirlo, deja que el servicio pida comandos y que la persona
los apruebe uno a uno.

![El programa de la computadora: la mascota duerme, llega un comando y pide permiso](docs/programa.gif)

```
servicio de IA ──internet──> Pi (servidor MCP) ──cable USB──> programa abierto en la computadora
```

Se usa con Claude, pero vale cualquier cliente de MCP que pueda mandar una cabecera `Authorization`. El servidor está
escrito en Go sobre la biblioteca estándar, sin dependencias ([por qué](docs/tecnologia.md)).

## Documentación

- [docs/exec.md](docs/exec.md): cómo viajan los comandos, el programa de la computadora, los límites y la seguridad.
- [docs/pi.md](docs/pi.md): preparar la Pi, qué se instala en Linux, el USB, la página del WiFi y averías.
- [docs/tecnologia.md](docs/tecnologia.md): por qué Go, por qué dos versiones y qué se midió.

## Estado

| Pieza | Estado |
|---|---|
| Servidor MCP con token | Hecho |
| Túnel HTTPS (Tailscale Funnel) | Hecho |
| Gadget USB: red, disco y teclado a la vez | Hecho |
| Página para elegir el WiFi, por el cable USB | Hecha |
| `exec`: comandos en la computadora | Hecho |
| Programa de la computadora, en la unidad PI-MCP | Hecho; probado en Windows 10 |
| Herramientas MCP para archivos, disco y teclado | Pendientes |

## Herramientas

| Herramienta | Qué hace |
|---|---|
| `status` | Estado de la Pi: modelo, temperatura, RAM, disco, carga y tiempo encendida |
| `pc_status` | Si hay una computadora lista y cuál es su sistema, su shell, su usuario y su carpeta |
| `exec` | Ejecuta un comando en la computadora, nunca en la Pi |
| `power_off` | Apaga la Pi para poder desconectarla. Para encenderla hay que quitarle y ponerle la corriente |
| `reboot` | Reinicia la Pi. Vuelve sola en unos dos minutos |

`power_off` y `reboot` empiezan a los cinco segundos, para que la respuesta llegue antes de que caiga la red. Si hay
comandos de `exec` en marcha se niegan, salvo con `force`.

Admite las versiones `2026-07-28`, `2025-11-25` y `2025-06-18` de MCP. Responde siempre con JSON: no hay
streams ni `subscriptions/listen`.

## Uso

1. Conecta la Pi con un **cable de datos** a su puerto USB, no al que pone PWR IN. Tarda unos 31 segundos en aparecer.
2. Si no tiene internet, abre `http://10.55.0.1` y elige un WiFi. La primera visita crea la contraseña de la página.
3. Abre `PI-MCP.exe` en la unidad PI-MCP y espera a que diga "Conectada".
4. Pídele algo al servicio de IA. Cuando llegue un comando, **S** lo permite y **N** lo rechaza.
5. Para desconectarla, expulsa la unidad PI-MCP si copiaste algo en ella, pídele al servicio de IA que apague la Pi y
   espera a que su luz verde quede apagada del todo.

> **Quien tenga el token del MCP puede pedir comandos en la computadora mientras el programa esté abierto**, con los
> permisos de quien lo abrió. Lee [la parte de seguridad](docs/exec.md#seguridad) antes de usar el modo automático.

## Instalar

Requisitos: Go 1.26 y una Pi Zero W con Raspberry Pi OS Lite de 32 bits ([cómo grabarla](docs/pi.md#orden-de-instalación)).

### 1. Compilar para la Pi

Desde PowerShell:

```powershell
$env:CGO_ENABLED='0'; $env:GOOS='linux'; $env:GOARCH='arm'; $env:GOARM='6'
go build -trimpath -ldflags "-s -w" -o deploy/pi-mcp .
go build -trimpath -ldflags "-s -w" -o deploy/panel/pi-panel ./cmd/pi-panel
go build -trimpath -ldflags "-s -w" -o deploy/backend/pi-backend ./cmd/pi-backend
Remove-Item Env:CGO_ENABLED, Env:GOOS, Env:GOARCH, Env:GOARM
```

### 2. Instalar en la Pi

Entra por WiFi: el instalador del USB corta la conexión por el cable.

```bash
scp -r deploy usuario@raspberrypi.local:pi-mcp
ssh -t usuario@raspberrypi.local
```

Ya dentro de la Pi, en este orden:

```bash
sudo sh pi-mcp/install.sh             # servidor MCP, solo en 127.0.0.1:8080
sudo sh pi-mcp/tailscale/install.sh   # túnel HTTPS; opcional
sudo sh pi-mcp/usb/install.sh         # red, disco y teclado; la primera vez pide reiniciar
sudo sh pi-mcp/panel/install.sh       # página del WiFi
sudo sh pi-mcp/backend/install.sh     # comandos hacia la computadora
```

Si el del USB pide reiniciar, hazlo con `sudo reboot`, vuelve a entrar y sigue con los dos últimos. Repetirlos
actualiza cada pieza y conserva el token, la contraseña y el contenido del disco.

### 3. Copiar el programa a la unidad PI-MCP

Se compila aparte, con Go 1.20, para que funcione en versiones viejas de Windows:

```bash
go install golang.org/dl/go1.20.14@latest && go1.20.14 download
cd cli
go1.20.14 run ./build    # deja los programas en cli/dist
```

Copia `cli/dist/PI-MCP.exe` a la unidad **desde la computadora**, no desde la Pi: escribir en el disco por los dos
lados a la vez lo corrompe.

### 4. Conectar el servicio de IA

Hacen falta dos datos, y los dos se ven en la Pi:

```bash
tailscale funnel status        # dirección pública; añádele /mcp al final
sudo cat /etc/pi-mcp/token     # el token
```

En Claude Code:

```bash
claude mcp add --transport http pi-mcp https://TU-DIRECCION/mcp --header "Authorization: Bearer TU_TOKEN"
```

En la app de Claude se añade como [conector personalizado](https://claude.com/docs/connectors/custom), sin inicio de
sesión y con la cabecera `Authorization` de valor `Bearer TU_TOKEN`. Las cabeceras están en beta y no aparecen en
todas las cuentas. Después de instalar una herramienta nueva, abre otra conversación: las que ya estaban abiertas
pueden seguir viendo la lista anterior.

## Desarrollo

```bash
go test ./test/                       # servidor, backend y página
cd cli && go1.20.14 test ./...        # programa de la computadora
```

```
main.go     arranque y apagado del servidor MCP
mcp/        protocolo: JSON-RPC, versiones, HTTP y token
tools/      herramientas que ve el servicio de IA
config/     token y dirección de escucha
backend/    lleva los comandos de exec a la computadora (cmd/pi-backend es su programa)
wifi/       redes WiFi mediante NetworkManager
panel/      página web del WiFi (cmd/pi-panel es su programa)
usbnet/     puertos que solo atienden por el cable USB
cli/        programa de la computadora, en su propio módulo de Go 1.20
deploy/     servicios de systemd e instaladores: MCP, tailscale/, usb/, panel/, backend/ y cloud-init/
docs/       documentación
test/       pruebas
```

Para añadir una herramienta: una función en `tools/` que devuelva un `mcp.Tool` y registrarla en `main.go`.

## Licencia

[MIT](LICENSE)
