# Pi MCP Gadget

Servidor MCP en Go para una **Raspberry Pi Zero W**, que después servirá a un gadget USB con la misma Pi para
usar Claude Code. El protocolo está escrito a mano sobre la biblioteca estándar, sin dependencias
([por qué](docs/tecnologia.md)).

## Estado

| Pieza | Estado |
|---|---|
| Servidor MCP con token | Hecho |
| Herramienta `status` | Hecha |
| Backend y herramientas `exec` y `pc_status` | Hechos |
| Herramientas de archivos | Pendientes |
| Túnel HTTPS (Tailscale Funnel) | Hecho |
| Gadget USB: red, disco y teclado a la vez | Hecho |
| Página para elegir el WiFi, por el cable USB | Hecha |
| Herramientas MCP para el disco y el teclado | Pendientes |
| Programa de la computadora, en la unidad PI-MCP | Pendiente; hay un cliente de prueba |

Admite las versiones `2026-07-28`, `2025-11-25` y `2025-06-18` de MCP. Responde siempre con JSON: no hay
streams ni `subscriptions/listen`.

## Desarrollo

Requisitos: Go 1.26.

```bash
go test ./test/
```

Compilar para la Pi, desde PowerShell:

```powershell
$env:CGO_ENABLED='0'; $env:GOOS='linux'; $env:GOARCH='arm'; $env:GOARM='6'
go build -trimpath -ldflags "-s -w" -o deploy/pi-mcp .
go build -trimpath -ldflags "-s -w" -o deploy/panel/pi-panel ./cmd/pi-panel
go build -trimpath -ldflags "-s -w" -o deploy/backend/pi-backend ./cmd/pi-backend
Remove-Item Env:CGO_ENABLED, Env:GOOS, Env:GOARCH, Env:GOARM
```

## Instalar en la Pi

```bash
scp -r deploy usuario@raspberrypi.local:pi-mcp
ssh -t usuario@raspberrypi.local "sudo sh pi-mcp/install.sh"
```

Crea un usuario sin privilegios, genera el token en `/etc/pi-mcp/token` y arranca el servicio. El servidor
solo escucha en `127.0.0.1:8080`.

Las demás piezas tienen su propio instalador y se lanzan igual:

```bash
sudo sh pi-mcp/tailscale/install.sh   # túnel HTTPS; opcional
sudo sh pi-mcp/usb/install.sh         # red, disco y teclado por USB
sudo sh pi-mcp/panel/install.sh       # página del WiFi en http://10.55.0.1
sudo sh pi-mcp/backend/install.sh     # exec: comandos hacia la computadora
```

Qué cambia cada una en Linux, dónde quedan los secretos y cómo se deshace: [docs/pi.md](docs/pi.md).

## exec: ejecutar en la computadora

`exec` no ejecuta nada en la Pi. El comando recorre este camino y la salida vuelve por el mismo:

```
Claude → pi-mcp → socket Unix → pi-backend → cable USB → programa abierto en la computadora
```

`pi-backend` tiene dos puertas. Por el socket, que solo puede abrir `pi-mcp`, entran los comandos. Por
`10.55.0.1:8081`, que solo atiende por el cable, la computadora los recoge y devuelve la salida; desde ahí no se
pueden pedir comandos.

**Quien tenga el token del MCP puede ejecutar comandos en la computadora mientras el programa esté abierto**, con
los permisos de quien lo abrió. Para probarlo sin el programa definitivo, que pregunta antes de cada comando:

```bash
go run ./cmd/pi-exec-prueba
```

### Estructura

```
main.go     arranque y apagado
mcp/        protocolo: JSON-RPC, versiones, HTTP y token
tools/      herramientas que ve Claude
config/     token y dirección de escucha
wifi/       redes WiFi mediante NetworkManager
panel/      página web del WiFi (cmd/pi-panel es su programa)
backend/    lleva los comandos de exec a la computadora (cmd/pi-backend es su programa)
usbnet/     puertos que solo atienden por el cable USB
deploy/     servicios de systemd e instaladores: MCP, tailscale/, usb/, panel/, backend/ y cloud-init/
test/       pruebas
```

Para añadir una herramienta: una función en `tools/` que devuelva un `mcp.Tool` y registrarla en `main.go`.

## Licencia

[MIT](LICENSE)
