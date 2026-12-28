# exec: comandos en la computadora

`exec` no ejecuta nada en la Pi. El comando recorre este camino y la salida vuelve por el mismo:

```
servicio de IA → túnel → pi-mcp → socket Unix → pi-backend → cable USB → programa de la computadora
```

`pi-mcp` y `pi-backend` son dos procesos con usuarios distintos para que el que está expuesto a internet no abra
ningún puerto hacia la computadora. `pi-backend` tiene dos puertas:

- **El socket** `/run/pi-backend/mcp.sock`, por el que entran los comandos. Solo lo abre el grupo `pi-mcp`.
- **`10.55.0.1:8081`**, atado al cable USB, donde la computadora recoge los comandos y devuelve la salida. Desde ahí
  no se pueden pedir comandos, y ni el WiFi ni el túnel llegan.

## Límites

| | |
|---|---|
| Plazo de un comando | 60 s; se puede pedir de 1 a 225 s |
| Comandos a la vez | 4; el programa los enseña de uno en uno |
| Salida que se devuelve | Los primeros y los últimos 8 KB de cada canal (stdout y stderr) |
| Computadoras a la vez | Una |

- El plazo incluye lo que la persona tarde en aprobar. El máximo es 225 s porque Claude corta las llamadas a los 240.
- Al vencer se mata el comando con todo lo que haya abierto y se devuelve la salida que hubiera, con `timed_out` y
  código -1.
- Cada comando es un proceso nuevo: no conserva la carpeta ni las variables, y no puede leer del teclado.

## El programa de la computadora

Al abrirlo busca la Pi y, si se pierde la conexión, vuelve a intentarlo solo.

| Tecla | Qué hace |
|---|---|
| **S** | Permite el comando. No responde durante los primeros 0,7 s, para no aprobar sin leer |
| **N** | Rechaza el comando |
| **A** | Activa el modo automático, que ejecuta sin preguntar. Pide confirmación; con A otra vez vuelve a preguntar |
| **Flechas, Re Pág y Av Pág** | Desplazan el comando y su salida |
| **Esc** | Cierra el programa. En Windows mata también el comando que estuviera en marcha |

En Windows los comandos van a Windows PowerShell, sin perfil y con la salida en UTF-8; en Linux, a `sh`. Empiezan en la
carpeta del usuario, no en la unidad, para no impedir que se expulse.

| Sistema | Archivo | Estado |
|---|---|---|
| Windows de 32 y 64 bits | `PI-MCP.exe` | Probado en Windows 10. Debería funcionar desde Windows 7 y Server 2008 R2, sin probar |
| Linux x86 de 32 y 64 bits | `pi-mcp-linux` | Compila, sin probar |
| Linux ARM de 64 bits | `pi-mcp-linux-arm64` | Compila, sin probar |

- En consolas anteriores a Windows 10 dibuja con 16 colores.
- El `.exe` está marcado para que Windows lo cargue entero en memoria y siga funcionando si se quita la unidad. Está
  sin probar.
- En Linux la unidad no conserva el permiso de ejecución: copia el archivo al disco y dale `chmod +x`.
- Con `-addr` se conecta a otra dirección, para desarrollo.

## Seguridad

- **El token da acceso a la computadora** mientras el programa esté abierto. Guárdalo como una contraseña. Para
  cambiarlo: `sudo rm /etc/pi-mcp/token` y repetir `install.sh`.
- **Los comandos tienen los permisos de quien abrió el programa.** Si se abre como administrador, los comandos
  también lo serán.
- **El modo automático quita el único control de la persona.** Empieza apagado cada vez que se abre el programa.
- **Las webs abiertas en la computadora no pueden usar el puerto 8081**: se rechaza todo lo que traiga `Origin` o un
  `Host` distinto. Otros programas de esa computadora sí pueden conectarse en lugar del nuestro y recibir los comandos.
- Cerrar el programa basta para que nadie pueda ejecutar nada. Para cortar `exec` desde la Pi:
  `sudo systemctl disable --now pi-backend`.
- Cada comando queda en el registro de la Pi, recortado a 200 caracteres, con su resultado:
  `journalctl -u pi-backend`. No escribas contraseñas en un comando.

## Escribir otro cliente

El programa y `pi-backend` solo comparten HTTP y JSON, así que el cliente puede estar en cualquier lenguaje. Los
mensajes están en [`backend/protocol.go`](../backend/protocol.go) y un cliente completo en
[`cli/link/link.go`](../cli/link/link.go).

1. `POST /session` con los datos del equipo: `hostname`, `os`, `arch`, `user`, `shell` y `cwd`. La respuesta no se
   cierra: trae un evento JSON por línea.
2. Eventos: `session` (trae el identificador para las demás rutas), `ping` cada 5 s, `run` (`id`, `command`, `cwd`,
   `timeout_seconds`) y `cancel` (`id`).
3. `POST /session/{sesión}/ping` cada 5 s. Con 15 s de silencio, la Pi da la conexión por perdida.
4. `POST /session/{sesión}/{id}/output/stdout` o `.../stderr` con la salida tal cual, en trozos de 32 KB como mucho.
5. `POST /session/{sesión}/{id}/exit` con `{"exit_code": 0}`, o con `{"exit_code": -1, "error": "motivo"}` si no se
   ejecutó.

Lo que va bien responde 204. Con 409 ya hay otro programa conectado, y con 410 la sesión ya no existe y hay que
volver al paso 1.
