# Configuración de la Pi

Todo lo que cambia en Linux respecto a una Raspberry Pi OS Lite de 32 bits (trixie) recién grabada, y qué
archivo del repositorio lo hace. Ningún secreto está aquí: se crean o se escriben en la propia Pi.

## Orden de instalación

1. Grabar la SD con usuario, clave SSH y WiFi ([ejemplos](../deploy/cloud-init)).
2. [`deploy/install.sh`](../deploy/install.sh): servidor MCP.
3. [`deploy/tailscale/install.sh`](../deploy/tailscale/install.sh): túnel HTTPS. Opcional.
4. [`deploy/usb/install.sh`](../deploy/usb/install.sh): red, disco y teclado por USB. Pide reiniciar la
   primera vez.
5. [`deploy/panel/install.sh`](../deploy/panel/install.sh): página del WiFi. Necesita el paso 4.
6. [`deploy/backend/install.sh`](../deploy/backend/install.sh): comandos hacia la computadora. Necesita los pasos
   2 y 4.

Todos se pueden repetir para actualizar. El del USB corta la conexión por el cable mientras se reinicia: hay
que lanzarlo entrando por WiFi.

## Qué queda en la Pi

| En la Pi | Origen | Para qué |
|---|---|---|
| `/usr/local/bin/pi-mcp` | se compila de `main.go` | Servidor MCP |
| `/etc/systemd/system/pi-mcp.service` | `deploy/pi-mcp.service` | Lo arranca con el usuario `pi-mcp`, sin privilegios |
| `/etc/pi-mcp/token` | lo genera `deploy/install.sh` | **Secreto.** Token de acceso al MCP |
| Paquete `tailscale` y Funnel | `deploy/tailscale/install.sh` | HTTPS público hacia `127.0.0.1:8080` |
| `/usr/local/sbin/pi-usb-gadget` | `deploy/usb/gadget.sh` | Describe al kernel los tres dispositivos USB |
| `/etc/systemd/system/pi-usb.service` | `deploy/usb/pi-usb.service` | Los presenta al arrancar y reparte IP por el cable |
| `/etc/udev/rules.d/70-pi-usb.rules` | `deploy/usb/70-pi-usb.rules` | El grupo `input` puede usar el teclado |
| `/var/lib/pi-usb/disco.img` | lo crea `deploy/usb/install.sh` | Contenido del disco USB: 2 GB, FAT32 |
| `/boot/firmware/config.txt` | lo edita `deploy/usb/install.sh` | `dtoverlay=dwc2,dr_mode=peripheral` |
| `/etc/cloud/cloud-init.disabled` | lo crea `deploy/usb/install.sh` | cloud-init ya no retrasa el arranque |
| `/usr/local/bin/pi-panel` | se compila de `cmd/pi-panel` | Página del WiFi |
| `/etc/systemd/system/pi-panel.service` | `deploy/panel/pi-panel.service` | La arranca con el usuario `pi-panel` |
| `/etc/polkit-1/rules.d/50-pi-panel.rules` | `deploy/panel/50-pi-panel.rules` | Ese usuario puede cambiar el WiFi sin ser root |
| `/var/lib/pi-panel/password` | la crea la página en la primera visita | **Secreto.** Contraseña de la página, derivada |
| `/usr/local/bin/pi-backend` | se compila de `cmd/pi-backend` | Lleva los comandos de `exec` a la computadora |
| `/etc/systemd/system/pi-backend.service` | `deploy/backend/pi-backend.service` | Lo arranca con el usuario `pi-backend` |
| `/run/pi-backend/mcp.sock` | lo crea el servicio | Entrada de los comandos; solo la abre el grupo `pi-mcp` |

Las redes WiFi que se añaden desde la página las guarda NetworkManager en
`/etc/NetworkManager/system-connections/`, con sus claves.

## USB

El puerto de datos de la Pi funciona como dispositivo, no como anfitrión: ya no admite que se le enchufe un
teclado. `gadget.sh` arma con configfs un dispositivo compuesto:

- **Red** (RNDIS): Windows usa el driver que ya trae. La Pi es `10.55.0.1` y la computadora recibe otra IP por
  DHCP, sin puerta de enlace, así que conserva su internet.
- **Disco**: aparece como una memoria llamada `PI-MCP`. La Pi no debe escribir en la imagen mientras la
  computadora la tenga montada, porque se corrompe.
- **Teclado**: informes de 8 bytes en `/dev/hidg0`. Envía posiciones de tecla, no letras: el texto depende de la
  distribución que use la computadora.

La red va primera. Si el disco o el teclado fallan, se queda sola, porque es la entrada a la Pi. Si la
computadora no acepta una versión nueva, `install.sh` vuelve a la anterior.

Medido en una Zero W conectada a Windows 10: los tres dispositivos se presentan unos 31 segundos después de
arrancar. Justo antes, Windows puede avisar durante uno o dos segundos de que no reconoce el dispositivo.

Quien entre a la Pi con un usuario del grupo `input` puede escribir en la computadora conectada.

## Comandos hacia la computadora

`pi-backend` escucha en `10.55.0.1:8081` atado a `usb0`: ni el WiFi ni el túnel llegan a él. Cada comando queda en
el registro, recortado a 200 caracteres, con su resultado: `journalctl -u pi-backend`. Para cortar `exec` sin tocar
lo demás: `sudo systemctl disable --now pi-backend`.

## Cambios que conviene recordar

- Con cloud-init desactivado, editar `user-data` o `network-config` en la SD ya no tiene efecto. Para
  reactivarlo: `sudo rm /etc/cloud/cloud-init.disabled`.
- La página del WiFi solo atiende por el cable. Si se olvida su contraseña, se borra
  `/var/lib/pi-panel/password` y se reinicia `pi-panel`.
- Al cambiar las funciones USB hay que subir `bcdDevice` en `gadget.sh`: Windows recuerda los descriptores.
