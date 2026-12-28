#!/bin/sh
# Instala o actualiza la red, el disco y el teclado por USB. Uso: sudo ./install.sh
# Entra por WiFi: al reiniciar el USB se corta la sesión que venga por el cable.
set -eu
cd "$(dirname "$0")"
[ "$(id -u)" = 0 ] || { echo "Ejecuta: sudo ./install.sh" >&2; exit 1; }
[ -x /usr/sbin/dnsmasq ] || { echo "Falta dnsmasq-base" >&2; exit 1; }

SCRIPT=/usr/local/sbin/pi-usb-gadget
UNIT=/etc/systemd/system/pi-usb.service
IMG=/var/lib/pi-usb/disco.img
PREV=/var/lib/pi-usb/anterior

connected() { grep -qx configured /sys/class/udc/*/state 2>/dev/null; }

# El disco se crea una sola vez: al actualizar se conservan sus archivos.
mkdir -p "$PREV"
if [ ! -f "$IMG" ]; then
    rm -f "$IMG.tmp"
    fallocate -l 2G "$IMG.tmp"
    /usr/sbin/mkfs.vfat -F 32 -n PI-MCP "$IMG.tmp"
    mv "$IMG.tmp" "$IMG"
fi

had_pc=no
if connected; then had_pc=yes; fi
rollback=no
if [ -f "$SCRIPT" ] && [ -f "$UNIT" ]; then
    cp -p "$SCRIPT" "$PREV/gadget.sh"
    cp -p "$UNIT" "$PREV/pi-usb.service"
    rollback=yes
fi

install -m 644 70-pi-usb.rules /etc/udev/rules.d/70-pi-usb.rules
udevadm control --reload
install -m 755 gadget.sh "$SCRIPT"
install -m 644 pi-usb.service "$UNIT"

# cloud-init solo sirve en el primer encendido y después retrasa cada arranque.
# Para reactivarlo, borra este archivo.
if [ -d /etc/cloud ] && [ -f /var/lib/cloud/instance/boot-finished ]; then
    touch /etc/cloud/cloud-init.disabled
fi

BOOT=/boot/firmware/config.txt
reboot=no
if ! grep -q '^dtoverlay=dwc2,dr_mode=peripheral' "$BOOT"; then
    cp "$BOOT" "$BOOT.antes-usb"
    printf '\n[all]\ndtoverlay=dwc2,dr_mode=peripheral\n' >> "$BOOT"
    reboot=yes
fi

systemctl daemon-reload
systemctl enable pi-usb
if [ "$reboot" = yes ]; then
    echo "Listo. Reinicia la Pi para activar el USB: sudo reboot"
    exit 0
fi

check() {
    systemctl restart pi-usb || return 1
    [ "$had_pc" = yes ] || return 0
    i=0
    while [ $i -lt 30 ]; do
        ! connected || return 0
        i=$((i + 1))
        sleep 1
    done
    return 1
}

if ! check; then
    journalctl -u pi-usb -n 20 --no-pager
    [ "$rollback" = yes ] || { echo "El USB no arrancó" >&2; exit 1; }
    echo "La computadora no aceptó la versión nueva: vuelvo a la anterior" >&2
    install -m 755 "$PREV/gadget.sh" "$SCRIPT"
    install -m 644 "$PREV/pi-usb.service" "$UNIT"
    systemctl daemon-reload
    systemctl restart pi-usb
    exit 1
fi
journalctl -u pi-usb -n 5 --no-pager
echo "Listo. La computadora conectada debe ver la red, el disco PI-MCP y el teclado"
