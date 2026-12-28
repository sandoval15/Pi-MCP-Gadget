#!/bin/sh
# Instala o actualiza pi-mcp en la Pi. Uso: sudo ./install.sh
set -eu
cd "$(dirname "$0")"
[ "$(id -u)" = 0 ] || { echo "Ejecuta: sudo ./install.sh" >&2; exit 1; }

id pi-mcp >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin pi-mcp

install -d -m 700 /etc/pi-mcp
if [ ! -s /etc/pi-mcp/token ]; then
    umask 077
    od -An -N32 -tx1 /dev/urandom | tr -d ' \n' > /etc/pi-mcp/token
fi

install -m 755 pi-mcp /usr/local/bin/pi-mcp
install -m 644 50-pi-mcp.rules /etc/polkit-1/rules.d/50-pi-mcp.rules
install -m 644 pi-mcp.service /etc/systemd/system/pi-mcp.service
systemctl daemon-reload
systemctl enable pi-mcp
systemctl restart pi-mcp
sleep 2
systemctl is-active pi-mcp || { journalctl -u pi-mcp -n 20 --no-pager; exit 1; }

for can in CanPowerOff CanReboot; do
    answer=$(runuser -u pi-mcp -- busctl call org.freedesktop.login1 /org/freedesktop/login1 \
        org.freedesktop.login1.Manager "$can") || answer="sin respuesta"
    [ "$answer" = 's "yes"' ] || { echo "El MCP no puede apagar o reiniciar la Pi: $can dice $answer" >&2; exit 1; }
done

echo "Listo. Para ver tu token: sudo cat /etc/pi-mcp/token"
