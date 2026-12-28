#!/bin/sh
# Instala Tailscale y publica pi-mcp en internet con Funnel. Uso: sudo sh install.sh
set -eu
[ "$(id -u)" = 0 ] || { echo "Ejecuta: sudo sh install.sh" >&2; exit 1; }
systemctl is-active -q pi-mcp || { echo "Instala antes el servidor MCP (deploy/install.sh)" >&2; exit 1; }

if ! command -v tailscale >/dev/null; then
    base=https://pkgs.tailscale.com/stable/raspbian/trixie
    curl -fsSL "$base.noarmor.gpg" -o /usr/share/keyrings/tailscale-archive-keyring.gpg
    curl -fsSL "$base.tailscale-keyring.list" -o /etc/apt/sources.list.d/tailscale.list
    chmod 644 /usr/share/keyrings/tailscale-archive-keyring.gpg /etc/apt/sources.list.d/tailscale.list
    apt-get update
    DEBIAN_FRONTEND=noninteractive apt-get install -y tailscale
fi
systemctl enable --now tailscaled

echo "Si sale un enlace, ábrelo para conectar la Pi a tu cuenta o permitir Funnel"
tailscale up --operator="${SUDO_USER:?ejecuta con sudo desde tu usuario}"
tailscale funnel --bg http://127.0.0.1:8080
tailscale funnel status
