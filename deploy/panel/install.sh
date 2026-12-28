#!/bin/sh
# Instala o actualiza la página web de la Pi. Uso: sudo ./install.sh
set -eu
cd "$(dirname "$0")"
[ "$(id -u)" = 0 ] || { echo "Ejecuta: sudo ./install.sh" >&2; exit 1; }
[ -f /etc/systemd/system/pi-usb.service ] || { echo "Instala antes el modo USB (deploy/usb)" >&2; exit 1; }

id pi-panel >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin pi-panel

install -m 755 pi-panel /usr/local/bin/pi-panel
install -m 644 50-pi-panel.rules /etc/polkit-1/rules.d/50-pi-panel.rules
install -m 644 pi-panel.service /etc/systemd/system/pi-panel.service
sleep 1
runuser -u pi-panel -- /usr/local/bin/pi-panel -check

systemctl daemon-reload
systemctl enable pi-panel
systemctl restart pi-panel
sleep 3
systemctl is-active pi-panel || { journalctl -u pi-panel -n 20 --no-pager; exit 1; }
echo "Listo. Abre http://10.55.0.1 en la computadora conectada por USB"
