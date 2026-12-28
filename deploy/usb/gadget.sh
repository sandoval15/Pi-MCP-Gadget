#!/bin/sh
# Presenta la Pi por USB como adaptador Ethernet, unidad de almacenamiento y teclado.
# Uso: gadget.sh start|stop
set -eu
G=/sys/kernel/config/usb_gadget/pi
IP=10.55.0.1/29
IMG=/var/lib/pi-usb/disco.img

# add_storage y add_keyboard se llaman desde un "if", donde "set -e" no actúa:
# por eso van encadenadas con &&.
add_storage() {
    [ -f "$IMG" ] &&
    mkdir functions/mass_storage.disco &&
    echo 1 > functions/mass_storage.disco/lun.0/removable &&
    echo "Pi MCP  Disco" > functions/mass_storage.disco/lun.0/inquiry_string &&
    echo "$IMG" > functions/mass_storage.disco/lun.0/file &&
    ln -s functions/mass_storage.disco configs/c.1/
}

# Teclado estándar de 8 bytes: modificadores, reservado y seis teclas.
add_keyboard() {
    mkdir functions/hid.teclado &&
    echo 1 > functions/hid.teclado/protocol &&
    echo 1 > functions/hid.teclado/subclass &&
    echo 8 > functions/hid.teclado/report_length &&
    echo 1 > functions/hid.teclado/no_out_endpoint &&
    printf '\005\001\011\006\241\001\005\007\031\340\051\347\025\000\045\001\165\001\225\010\201\002\225\001\165\010\201\003\225\005\165\001\005\010\031\001\051\005\221\002\225\001\165\003\221\003\225\006\165\010\025\000\045\145\005\007\031\000\051\145\201\000\300' > functions/hid.teclado/report_desc &&
    ln -s functions/hid.teclado configs/c.1/
}

drop() {
    rm -f "configs/c.1/$1"
    [ ! -d "functions/$1" ] || rmdir "functions/$1"
}

start() {
    modprobe dwc2
    modprobe libcomposite
    mountpoint -q /sys/kernel/config || mount -t configfs none /sys/kernel/config
    i=0
    until UDC=$(ls /sys/class/udc) && [ -n "$UDC" ]; do
        i=$((i + 1))
        [ $i -lt 20 ] || { echo "No hay controlador USB en modo periférico: revisa dtoverlay=dwc2 en config.txt" >&2; exit 1; }
        sleep 0.5
    done

    serial=$(tr -d '\0' < /proc/device-tree/serial-number)
    mac=$(printf %s "$serial" | tail -c 10 | sed 's/../:&/g')

    mkdir "$G"
    cd "$G"
    echo 0x1d6b > idVendor
    echo 0x0104 > idProduct
    # Windows recuerda los descriptores por versión: subirla al cambiar las funciones.
    echo 0x0200 > bcdDevice
    echo 0x0200 > bcdUSB
    echo 0xEF > bDeviceClass
    echo 0x02 > bDeviceSubClass
    echo 0x01 > bDeviceProtocol
    mkdir strings/0x409
    echo "$serial" > strings/0x409/serialnumber
    echo "Raspberry Pi" > strings/0x409/manufacturer
    echo "Pi MCP" > strings/0x409/product

    mkdir -p configs/c.1/strings/0x409
    echo "Ethernet, disco y teclado" > configs/c.1/strings/0x409/configuration
    echo 500 > configs/c.1/MaxPower

    # MAC fijas: con otra, Windows crearía un adaptador nuevo en cada arranque.
    mkdir functions/rndis.usb0
    echo "02$mac" > functions/rndis.usb0/host_addr
    echo "06$mac" > functions/rndis.usb0/dev_addr

    # Estos identificadores hacen que Windows cargue su propio driver RNDIS.
    echo e0 > functions/rndis.usb0/class
    echo 01 > functions/rndis.usb0/subclass
    echo 03 > functions/rndis.usb0/protocol
    echo RNDIS > functions/rndis.usb0/os_desc/interface.rndis/compatible_id
    echo 5162001 > functions/rndis.usb0/os_desc/interface.rndis/sub_compatible_id
    echo 1 > os_desc/use
    echo 0xcd > os_desc/b_vendor_code
    echo MSFT100 > os_desc/qw_sign

    # La red va primera, y si lo demás falla se queda sola: es la entrada a la Pi.
    ln -s functions/rndis.usb0 configs/c.1/
    if ! add_storage; then
        echo "Sin unidad de almacenamiento: no se pudo preparar $IMG" >&2
        drop mass_storage.disco
    fi
    if ! add_keyboard; then
        echo "Sin teclado: no se pudo preparar la función HID" >&2
        drop hid.teclado
    fi
    ln -s configs/c.1 os_desc/
    if ! echo "$UDC" > UDC; then
        echo "El controlador rechazó las tres funciones: arranco solo con la red" >&2
        drop mass_storage.disco
        drop hid.teclado
        echo "$UDC" > UDC
    fi

    ifname=$(cat functions/rndis.usb0/ifname)
    [ "$ifname" = usb0 ] || { echo "La interfaz se llama $ifname y no usb0" >&2; exit 1; }
    ip addr replace "$IP" dev usb0
    ip link set usb0 up
}

stop() {
    [ -d "$G" ] || return 0
    cd "$G"
    echo "" > UDC 2>/dev/null || true
    rm -f os_desc/c.1
    drop hid.teclado
    drop mass_storage.disco
    drop rndis.usb0
    [ ! -d configs/c.1/strings/0x409 ] || rmdir configs/c.1/strings/0x409
    [ ! -d configs/c.1 ] || rmdir configs/c.1
    [ ! -d strings/0x409 ] || rmdir strings/0x409
    cd /
    rmdir "$G"
}

case "${1:-}" in
    start) stop; start ;;
    stop) stop ;;
    *) echo "Uso: gadget.sh start|stop" >&2; exit 2 ;;
esac
