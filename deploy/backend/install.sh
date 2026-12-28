#!/bin/sh
# Instala o actualiza el backend de exec en la Pi. Uso: sudo ./install.sh
set -eu
cd "$(dirname "$0")"
[ "$(id -u)" = 0 ] || { echo "Ejecuta: sudo ./install.sh" >&2; exit 1; }
[ -f /etc/systemd/system/pi-usb.service ] || { echo "Instala antes el modo USB (deploy/usb)" >&2; exit 1; }
id pi-mcp >/dev/null 2>&1 || { echo "Instala antes el servidor MCP (deploy/install.sh)" >&2; exit 1; }

id pi-backend >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin pi-backend

install -m 755 pi-backend /usr/local/bin/pi-backend
install -m 644 pi-backend.service /etc/systemd/system/pi-backend.service
systemctl daemon-reload
systemctl enable pi-backend
systemctl restart pi-backend
sleep 3
systemctl is-active pi-backend || { journalctl -u pi-backend -n 20 --no-pager; exit 1; }
echo "Listo. La computadora conectada por USB ya puede abrir su programa"
