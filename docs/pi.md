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

Los pasos 1 a 6 no copian el programa de la computadora: se copia al final desde ella
([cómo](../README.md#3-copiar-el-programa-a-la-unidad-pi-mcp)).

Todos los instaladores se pueden repetir para actualizar. El del USB corta la conexión por el cable mientras se reinicia: hay
que lanzarlo entrando por WiFi.

## Qué queda en la Pi

| En la Pi | Origen | Para qué |
|---|---|---|
| `/usr/local/bin/pi-mcp` | se compila de `main.go` | Servidor MCP |
| `/etc/systemd/system/pi-mcp.service` | `deploy/pi-mcp.service` | Lo arranca con el usuario `pi-mcp`, sin privilegios |
| `/etc/polkit-1/rules.d/50-pi-mcp.rules` | `deploy/50-pi-mcp.rules` | Ese usuario puede apagar y reiniciar la Pi sin ser root |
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

## Página del WiFi

En `http://10.55.0.1`, solo por el cable: ni el WiFi ni el túnel llegan a ella. La primera visita crea su contraseña, de
8 caracteres o más. Permite buscar redes, conectarse, guardar una para más tarde y olvidar las que ya no sirven. La
Zero W solo ve redes de 2,4 GHz.

Corre con el usuario `pi-panel`, que solo puede cambiar el WiFi. Si se olvida la contraseña:

```bash
sudo rm /var/lib/pi-panel/password
sudo systemctl restart pi-panel
```

## Puertos

| Dirección | Quién escucha | Quién llega |
|---|---|---|
| `127.0.0.1:8080` | `pi-mcp` | La propia Pi y, con el token, internet a través del túnel |
| `10.55.0.1:80` | `pi-panel` | La computadora, por el cable |
| `10.55.0.1:8081` | `pi-backend` | La computadora, por el cable ([exec](exec.md)) |
| Puerto 22 | SSH | La red local y el cable; con la configuración de ejemplo, solo con clave |

## Si algo falla

```bash
systemctl status pi-mcp pi-usb pi-panel pi-backend
journalctl -u pi-backend -n 30        # o el servicio que falle
tailscale funnel status
```

| Síntoma | Qué mirar |
|---|---|
| La computadora no ve nada | El cable debe ser de datos e ir al puerto USB, no a PWR IN. Espera un minuto |
| Windows avisa de un USB desconocido al arrancar | Es normal durante uno o dos segundos |
| La página o el programa no conectan | Que `ping 10.55.0.1` responda desde la computadora |
| El programa dice que ya hay otro conectado | Está abierto en otra ventana. Tras un corte, espera 15 segundos |
| `exec` dice que no hay ninguna computadora | Hay que abrir el programa de la unidad PI-MCP |
| El servicio de IA no llega a la Pi | El WiFi de la Pi y `tailscale funnel status` |

## Cambios que conviene recordar

- Con cloud-init desactivado, editar `user-data` o `network-config` en la SD ya no tiene efecto. Para
  reactivarlo: `sudo rm /etc/cloud/cloud-init.disabled`.
- `deploy/usb/install.sh` guarda una copia de `config.txt` en `/boot/firmware/config.txt.antes-usb` la primera vez.
- No actives `rpi-usb-gadget`, que viene con Raspberry Pi OS: ocupa el único controlador USB y deja fuera a `pi-usb`.
- Al cambiar las funciones USB hay que subir `bcdDevice` en `gadget.sh`: Windows recuerda los descriptores.
